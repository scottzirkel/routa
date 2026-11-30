package supervisor

import (
	"strings"
	"testing"
)

func TestParseStates(t *testing.T) {
	out := `Id=routa-action-shop-1_queue.service
LoadState=loaded
ActiveState=active
SubState=running
Result=success
ExecMainStatus=0
WorkingDirectory=/code/shop-worktrees/1

Id=routa-action-shop-1_vite.service
LoadState=loaded
ActiveState=failed
SubState=failed
Result=start-limit-hit
ExecMainStatus=127
NRestarts=5
WorkingDirectory=/code/shop-worktrees/1

Id=routa-action-shop-1_mail.service
LoadState=not-found
ActiveState=inactive
SubState=dead
Result=success
ExecMainStatus=0
WorkingDirectory=
`
	states := parseStates(out)
	if len(states) != 3 {
		t.Fatalf("states = %#v", states)
	}
	if s := states[0]; !s.Running() || s.Label() != "running" || s.WorkingDirectory != "/code/shop-worktrees/1" {
		t.Errorf("queue = %#v, %s", s, s.Label())
	}
	if s := states[1]; s.Running() || s.Label() != "failed (exit 127)" || s.NRestarts != 5 {
		t.Errorf("vite = %#v, %s", s, s.Label())
	}
	if s := states[2]; s.Running() || s.Label() != "stopped" {
		t.Errorf("mail = %#v, %s", s, s.Label())
	}
	restarting := State{ActiveState: "activating", SubState: "auto-restart"}
	if !restarting.Running() || restarting.Label() != "restarting" {
		t.Errorf("auto-restart = %s", restarting.Label())
	}
}

func TestRenderSystemdQuotesArgsWithSpaces(t *testing.T) {
	got, err := RenderSystemd(Spec{
		Name:        "routa-x.service",
		Description: "x",
		Exec:        []string{"/usr/bin/x", "--data", "/home/me/My Sites/x", "$MAINPID"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `ExecStart=/usr/bin/x --data "/home/me/My Sites/x" $MAINPID`+"\n") {
		t.Fatalf("unit:\n%s", got)
	}
}

func TestRenderSystemdRefusesBadSpecs(t *testing.T) {
	for _, spec := range []Spec{
		{Name: "routa-x", Exec: []string{"/x"}},
		{Name: "routa-x.service"},
		{Name: "routa-x.service", Exec: []string{"/x"}, ReloadExec: []string{"/x"}, ReloadSignal: "HUP"},
	} {
		if _, err := RenderSystemd(spec); err == nil {
			t.Errorf("rendered %#v", spec)
		}
	}
}

func TestExistsAndExecArgsReadSavedUnits(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	spec := Spec{Name: "routa-x.service", Description: "x", Exec: []string{"/usr/bin/x", "--listen", "127.0.0.1:8026"}}
	if Exists(spec.Name) {
		t.Fatal("exists before write")
	}
	if err := Write(spec); err != nil {
		t.Fatal(err)
	}
	if !Exists(spec.Name) {
		t.Fatal("missing after write")
	}
	args, err := ExecArgs(spec.Name)
	if err != nil || strings.Join(args, " ") != "/usr/bin/x --listen 127.0.0.1:8026" {
		t.Fatalf("args = %q, %v", args, err)
	}
	if got := ExecProgram(spec.Name); got != "/usr/bin/x" {
		t.Fatalf("program = %q", got)
	}
	if err := Remove(spec.Name, "routa-missing.service"); err != nil {
		t.Fatal(err)
	}
	if Exists(spec.Name) {
		t.Fatal("exists after remove")
	}
}
