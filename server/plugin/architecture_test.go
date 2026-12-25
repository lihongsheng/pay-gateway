package plugin

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestContractLifecycle(t *testing.T) {
	ctx := InitContext{contracts: &contracts{values: make(map[reflect.Type]any)}}
	if err := Provide[error](ctx, fs.ErrClosed); err != nil {
		t.Fatal(err)
	}
	if _, ok := Resolve[error](ctx); ok {
		t.Fatal("resolved before all providers registered")
	}
	if Provide[error](ctx, fs.ErrExist) == nil {
		t.Fatal("accepted duplicate provider")
	}
	ctx.contracts.sealed = true
	if v, ok := Resolve[error](ctx); !ok || v != fs.ErrClosed {
		t.Fatal("missing contract")
	}
	if _, ok := Resolve[error](InitContext{}); ok {
		t.Fatal("leaked between initializations")
	}
	if Provide[error](ctx, fs.ErrExist) == nil {
		t.Fatal("registration after initialization")
	}
}
func TestPluginBoundaries(t *testing.T) {
	const prefix = "github.com/lihongsheng/pay-gateway/plugin/"
	for _, name := range []string{"payment", "routing", "risk", "cashier"} {
		err := filepath.WalkDir(name, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			layer := strings.Split(filepath.ToSlash(path), "/")[1]
			core := layer == "application" || layer == "domain" || layer == "repo" || layer == "contract" || layer == "dto"
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range file.Imports {
				dep, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if strings.HasPrefix(dep, prefix) && !strings.HasPrefix(dep, prefix+name+"/") {
					parts := strings.Split(strings.TrimPrefix(dep, prefix), "/")
					if core || len(parts) < 2 || parts[1] != "contract" {
						t.Errorf("%s: forbidden plugin dependency %s", path, dep)
					}
				}
				if !core {
					continue
				}
				for _, bad := range []string{"gorm.io/", "github.com/redis/", "github.com/gin-gonic/", "github.com/rabbitmq/", "github.com/apache/rocketmq", "github.com/lihongsheng/pay-gateway/global", "github.com/lihongsheng/pay-gateway/queue", prefix + name + "/infrastructure", prefix + name + "/svc", prefix + name + "/bootstrap", prefix + name + "/api"} {
					if strings.HasPrefix(dep, bad) {
						t.Errorf("%s: external dependency %s", path, dep)
					}
				}
				if dep == "github.com/lihongsheng/payment-sdk" || dep == "github.com/lihongsheng/pay-gateway/plugin" || (layer != "application" && dep == prefix+name+"/application") {
					t.Errorf("%s: invalid dependency %s", path, dep)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
