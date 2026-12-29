// Command plugincoverage 按插件和架构层检查 Go 语句覆盖率，输出 CI 摘要。
package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"golang.org/x/tools/cover"
)

const root = "github.com/lihongsheng/pay-gateway/plugin/"

// 显式列出必须出现的层，防止测试范围缩小时漏掉整个插件。新插件也会按路径自动分组。
var required = []string{
	"cashier/domain", "cashier/repo", "cashier/service",
	"example/repo", "example/service",
	"payment/domain", "payment/repo", "payment/service",
	"risk/domain", "risk/repo", "risk/service",
	"routing/domain", "routing/repo", "routing/service",
}

// group 将新旧服务目录映射到同一层。仓储包含实际持久化实现和收银台的主题仓储。
func group(file string) string {
	path, ok := strings.CutPrefix(file, root)
	plugin, rest, found := strings.Cut(path, "/")
	if !ok || !found {
		return ""
	}
	switch {
	case strings.HasPrefix(rest, "domain/"):
		return plugin + "/domain"
	case strings.HasPrefix(rest, "application/"), strings.HasPrefix(rest, "service/"):
		return plugin + "/service"
	case strings.HasPrefix(rest, "repo/"), strings.HasPrefix(rest, "infrastructure/persistence/"), path == "cashier/infrastructure/themes.go":
		return plugin + "/repo"
	}
	return ""
}

type totals struct{ hit, all int }

// check 按语句数加权汇总。ParseProfiles 已合并同一代码块在不同测试包中的执行次数。
func check(w io.Writer, profiles []*cover.Profile, expected []string) bool {
	counts := map[string]totals{}
	for _, k := range expected {
		counts[k] = totals{}
	}
	for _, p := range profiles {
		k := group(p.FileName)
		if k == "" {
			continue
		}
		c := counts[k]
		for _, block := range p.Blocks {
			c.all += block.NumStmt
			if block.Count > 0 {
				c.hit += block.NumStmt
			}
		}
		counts[k] = c
	}
	keys := slices.Sorted(maps.Keys(counts))
	fmt.Fprintln(w, "| Plugin/layer | Statements | Coverage | Minimum | Result |")
	fmt.Fprintln(w, "|---|---:|---:|---:|---|")
	passed := len(keys) > 0
	for _, k := range keys {
		c := counts[k]
		min := 90
		if strings.HasSuffix(k, "/domain") {
			min = 95
		}
		status := "PASS"
		// 直接比较整数比例，避免未达标的数值被显示精度四舍五入后放行。
		if c.all == 0 || c.hit*100 < min*c.all {
			status = "FAIL"
			passed = false
		}
		fmt.Fprintf(w, "| %s | %d/%d | %.2f%% | %d%% | %s |\n", k, c.hit, c.all, 100*float64(c.hit)/float64(max(1, c.all)), min, status)
	}
	return passed
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: plugincoverage profile.out")
		os.Exit(2)
	}
	profiles, err := cover.ParseProfiles(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if !check(os.Stdout, profiles, required) {
		os.Exit(1)
	}
}
