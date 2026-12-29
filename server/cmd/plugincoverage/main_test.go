package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/tools/cover"
)

// 同一代码块可能被多个测试包执行，合并计数后再按语句数校验各层门槛。
func TestCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plugin.out")
	// 同一代码块在第一个测试包中未命中，在第二个测试包中命中。合并后应只统计一次。
	input := "mode: atomic\n" +
		root + "p/application/a.go:1.1,2.2 9 0\n" +
		root + "p/application/a.go:1.1,2.2 9 1\n" +
		root + "p/application/a.go:3.1,4.2 1 0\n"
	require.NoError(t, os.WriteFile(path, []byte(input), 0600))
	profiles, err := cover.ParseProfiles(path)
	require.NoError(t, err)
	var buf bytes.Buffer
	require.True(t, check(&buf, profiles, []string{"p/service"}))
	require.Contains(t, buf.String(), "9/10")
	require.False(t, check(&buf, profiles, []string{"p/service", "p/repo"}))
	profiles[0].FileName = root + "p/domain/a.go"
	require.False(t, check(&buf, profiles, nil))
	require.Equal(t, "p/repo", group(root+"p/infrastructure/persistence/a.go"))
	require.Empty(t, group(root+"p/infrastructure/adapter/a.go"))
}

// 临界值按原始语句数判断，即使展示时四舍五入到门槛，也不能把未达标的结果判为通过。
func TestThresholds(t *testing.T) {
	for _, tc := range []struct {
		layer      string
		hit, total int
		pass       bool
	}{
		{"domain", 95, 100, true},
		{"domain", 94999, 100000, false},
		{"repo", 90, 100, true},
		{"service", 89999, 100000, false},
		{"service", 0, 0, false},
	} {
		profile := &cover.Profile{FileName: root + "new/" + tc.layer + "/sample.go", Blocks: []cover.ProfileBlock{
			{NumStmt: tc.hit, Count: 1}, {NumStmt: tc.total - tc.hit},
		}}
		require.Equal(t, tc.pass, check(io.Discard, []*cover.Profile{profile}, nil), "%s %d/%d", tc.layer, tc.hit, tc.total)
	}
}
