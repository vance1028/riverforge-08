package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"artarchive/internal/archive"
	"artarchive/internal/audit"
	"artarchive/internal/config"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		printUsage()
		return fmt.Errorf("missing command")
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	cfgPath := fs.String("config", "config.json", "path to config file")
	yes := fs.Bool("yes", false, "skip confirmation prompt")
	batch := fs.Int("batch-size", 0, "override configured batch size")
	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	if *batch > 0 {
		cfg.Archive.BatchSize = *batch
	}

	al, err := audit.Open(cfg.Output.AuditLog)
	if err != nil {
		return err
	}
	defer al.Close()

	eng, err := archive.New(cfg, al)
	if err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	switch cmd {
	case "preview":
		rep, err := eng.Preview(ctx)
		if err != nil {
			return err
		}
		printReport(rep, true)
		return nil
	case "run":
		plan, err := eng.BuildPlan(ctx)
		if err != nil {
			return err
		}
		rep := eng.SummarizePreview(plan)
		if err := eng.WritePreview(plan); err != nil {
			return err
		}
		rep.PreviewPath = cfg.Output.Manifest + ".preview.csv"
		printReport(rep, true)
		if !*yes && !confirm() {
			fmt.Println("已取消，未移动任何文件")
			return nil
		}
		r, err := eng.Execute(ctx, plan)
		if err != nil {
			return err
		}
		printReport(r, false)
		return nil
	case "resume":
		r, err := eng.Resume(ctx)
		if err != nil {
			return err
		}
		printReport(r, false)
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown command: %s", cmd)
	}
}

func confirm() bool {
	fmt.Print("确认执行归档？(y/N): ")
	var ans string
	if _, err := fmt.Scanln(&ans); err != nil {
		return false
	}
	return len(ans) > 0 && (ans[0] == 'y' || ans[0] == 'Y')
}

func printReport(r *archive.Report, preview bool) {
	if preview {
		fmt.Println("=== 预演结果（未移动文件）===")
		fmt.Printf("总计: %d  待归档: %d  失败: %d  重复: %d  已处理: %d\n",
			r.Total, r.ToMove, r.Failed, r.Duplicates, r.Skipped)
		if r.PreviewPath != "" {
			fmt.Printf("预演清单: %s\n", r.PreviewPath)
		}
		return
	}
	fmt.Println("=== 归档结果 ===")
	fmt.Printf("总计: %d  已归档: %d  跳过: %d  失败: %d  重复: %d\n",
		r.Total, r.Moved, r.Skipped, r.Failed, r.Duplicates)
	fmt.Printf("归档清单: %s\n", r.ManifestPath)
	fmt.Printf("异常报告: %s\n", r.ExceptionPath)
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "usage: artarchive <preview|run|resume> --config config.json [--yes] [--batch-size N]")
	fmt.Fprintln(os.Stderr, "  preview  生成预演结果（仅核对，不移动文件）")
	fmt.Fprintln(os.Stderr, "  run      先输出预演，确认后真正归档（--yes 跳过确认）")
	fmt.Fprintln(os.Stderr, "  resume   从断点续跑（幂等，自动跳过已完成）")
}
