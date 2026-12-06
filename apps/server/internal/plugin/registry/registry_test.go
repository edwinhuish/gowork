// Package registry 的生命周期状态机测试（plugins.md 第 14 节用例 4 的状态面）。
package registry

import "testing"

func TestSetStateOnMissingReturnsFalse(t *testing.T) {
	r := New()
	if r.SetState("ghost", StateDisabled) {
		t.Fatal("不存在的插件 SetState 应返回 false")
	}
}

func TestStateTransitions(t *testing.T) {
	r := New()
	r.Upsert(Plugin{Name: "note", Version: "1.0.0", State: StateVerified})
	for _, st := range []State{StateReady, StateDegraded, StateDisabled, StateQuarantined} {
		if !r.SetState("note", st) {
			t.Fatalf("转移到 %s 失败", st)
		}
		if got := r.Get("note").State; got != st {
			t.Fatalf("状态 = %s，期望 %s", got, st)
		}
	}
}

func TestGetReturnsCopy(t *testing.T) {
	r := New()
	r.Upsert(Plugin{Name: "note", State: StateReady})
	p := r.Get("note")
	p.State = StateDisabled
	if r.Get("note").State != StateReady {
		t.Fatal("Get 返回的应是副本，外层改动不该影响 registry")
	}
}

func TestRemoveAndList(t *testing.T) {
	r := New()
	r.Upsert(Plugin{Name: "b"})
	r.Upsert(Plugin{Name: "a"})
	if !r.Remove("b") || r.Remove("b") {
		t.Fatal("Remove 语义不对")
	}
	list := r.List()
	if len(list) != 1 || list[0].Name != "a" {
		t.Fatalf("List = %v", list)
	}
}
