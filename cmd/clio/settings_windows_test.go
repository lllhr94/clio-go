package main

import (
	"testing"

	"github.com/lllhr94/clio-go/internal/localnode"
)

func TestClientSettingsStoresAndDeletesServices(t *testing.T) {
	dir := t.TempDir()
	var serviceID string
	cleanup := t.Cleanup
	if !t.Run("add", func(t *testing.T) {
		h := openHarness(t, dir, false, nil)
		h.click(t, "打开设置")
		h.click(t, "添加模型服务")
		h.typeIn(t, "服务地址", "http://127.0.0.1:11434/v1")
		h.typeIn(t, "模型 ID", "local-demo")
		h.click(t, "无需密钥")
		h.click(t, "保存")
		first := h.modelChoice()
		if first.ID == "" || !first.Keyless {
			t.Fatalf("keyless service missing: %+v, UI=%q", first, h.Texts())
		}
		t.Cleanup(func() { h.node.RemoveService(first.ID) })
		h.click(t, "添加模型服务")
		h.typeIn(t, "服务地址", "https://example.invalid/v1")
		h.typeIn(t, "模型 ID", "keyed-demo")
		h.typeIn(t, "密钥", "test-only-secret")
		if visibleContains(h, "test-only-secret") {
			t.Fatal("password is visible while entering it")
		}
		h.click(t, "保存")
		got := h.modelChoice()
		if got.ID != first.ID && got.ID != "" {
			cleanup(func() { h.node.RemoveService(got.ID) })
		}
		if got.ID == first.ID || got.Provider != localnode.Compatible || got.Model != "keyed-demo" || got.Keyless {
			t.Fatalf("keyed service missing: %+v, UI=%q", got, h.Texts())
		}
		serviceID = got.ID
	}) {
		return
	}
	t.Run("reopen and delete", func(t *testing.T) {
		h := openHarness(t, dir, false, nil)
		if serviceID == "" {
			t.Fatal("missing saved service ID")
		}
		t.Cleanup(func() { h.node.RemoveService(serviceID) })
		h.click(t, "打开设置")
		if !visibleContains(h, "keyed-demo") || visibleContains(h, "test-only-secret") {
			t.Fatalf("saved service metadata missing or key exposed: %q", h.Texts())
		}
		h.click(t, "删除")
		h.click(t, "确认删除")
		if list, err := h.node.Services(); err != nil || len(list) != 0 {
			t.Fatalf("after deletion: %+v, %v", list, err)
		}
	})
}
