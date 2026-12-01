package sandbox

import (
	"strings"
	"testing"
)

func hasSequence(args []string, seq ...string) bool {
	if len(seq) == 0 {
		return true
	}
	for i := 0; i+len(seq) <= len(args); i++ {
		match := true
		for j, want := range seq {
			if args[i+j] != want {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func mustHave(t *testing.T, args []string, seq ...string) {
	t.Helper()
	if !hasSequence(args, seq...) {
		t.Fatalf("expected sequence %q in %q", seq, args)
	}
}

func mustNotHave(t *testing.T, args []string, values ...string) {
	t.Helper()
	for _, value := range values {
		for _, arg := range args {
			if arg == value {
				t.Fatalf("unexpected %q in %q", value, args)
			}
		}
	}
}

func TestRunArgsPython(t *testing.T) {
	d := NewDocker("docker", "tcp://dind:2376", true, "/certs")
	args := d.RunArgs(RunSpec{Language: Python, Name: "cap-test", SourceVolume: "srcvol"})

	mustHave(t, args,
		"--host", "tcp://dind:2376",
		"--tlsverify",
		"--tlscacert", "/certs/ca.pem",
		"--tlscert", "/certs/cert.pem",
		"--tlskey", "/certs/key.pem",
		"run",
		"--name", "cap-test",
		"--interactive",
		"--network", "none",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--read-only",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=16m",
		"--memory", "256m",
		"--memory-swap", "256m",
		"--cpus", "0.5",
		"--pids-limit", "64",
		"--user", "65534:65534",
		"-v", "srcvol:/work:ro",
		"python:3.14-slim",
		"python3", "-B", "-I", "/work/main.py",
	)
	mustNotHave(t, args, "--privileged", "--rm", "/var/run/docker.sock")
	if hasSequence(args, "--network", "host") {
		t.Fatal("host network is not allowed")
	}
}

func TestRunArgsJava(t *testing.T) {
	d := NewDocker("docker", "tcp://dind:2376", false, "")
	args := d.RunArgs(RunSpec{Language: Java, Name: "cap-java", ArtifactVolume: "outvol"})

	mustHave(t, args, "run", "--name", "cap-java")
	mustHave(t, args,
		"-v", "outvol:/out:ro",
		"eclipse-temurin:21-jdk-alpine",
		"java",
		"-XX:+UseSerialGC",
		"-Xms32m",
		"-Xmx128m",
		"-XX:ActiveProcessorCount=1",
		"-XX:-TieredCompilation",
		"-XX:CICompilerCount=1",
		"-cp", "/out",
		"Main",
	)
	mustNotHave(t, args, "--tlsverify")
}

func TestRunArgsGoArtifact(t *testing.T) {
	d := NewDocker("docker", "tcp://dind:2376", false, "")
	args := d.RunArgs(RunSpec{Language: Go, Name: "cap-go", ArtifactVolume: "outvol"})
	mustHave(t, args, "-v", "outvol:/out:ro", "golang:1.26-alpine", "/out/program")
}

func TestRunArgsJavaScript(t *testing.T) {
	d := NewDocker("docker", "tcp://dind:2376", false, "")
	args := d.RunArgs(RunSpec{Language: JavaScript, Name: "cap-js", SourceVolume: "srcvol"})
	mustHave(t, args, "node:24-alpine", "node", "/work/main.js")
}

func TestBuildArgsGo(t *testing.T) {
	d := NewDocker("docker", "tcp://dind:2376", false, "")
	args := d.BuildArgs(BuildSpec{Language: Go, Name: "cap-build", ArtifactVolume: "outvol"})

	mustHave(t, args, "run", "--name", "cap-build", "--interactive")
	mustHave(t, args,
		"--network", "none",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--read-only",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=64m",
	)
	mustHave(t, args, "--rm", "-v", "outvol:/out", "-e", "GOMAXPROCS=1", "golang:1.26-alpine", "sh", "-c")
	mustNotHave(t, args, "--user", "--privileged")
	if !containsScript(args, "go build") || !containsScript(args, "-o /out/program") {
		t.Fatalf("build script missing go build: %q", args)
	}
}

func TestBuildArgsJava(t *testing.T) {
	d := NewDocker("docker", "tcp://dind:2376", false, "")
	args := d.BuildArgs(BuildSpec{Language: Java, Name: "cap-build", ArtifactVolume: "outvol"})
	mustHave(t, args, "-v", "outvol:/out", "eclipse-temurin:21-jdk-alpine", "sh", "-c")
	if !containsScript(args, "javac") || !containsScript(args, "/tmp/src/Main.java") {
		t.Fatalf("build script missing javac: %q", args)
	}
}

func TestSourceArgs(t *testing.T) {
	d := NewDocker("docker", "tcp://dind:2376", false, "")
	args := d.SourceArgs(SourceSpec{Language: Python, Name: "cap-src", SourceVolume: "srcvol"})
	mustHave(t, args, "run", "--name", "cap-src", "--interactive")
	mustHave(t, args, "--rm", "-v", "srcvol:/work", "python:3.14-slim", "sh", "-c", "cat > /work/main.py")
}

func TestDockerCommands(t *testing.T) {
	d := NewDocker("docker", "tcp://dind:2376", false, "")
	mustHave(t, d.VolumeCreateArgs("v"), "volume", "create", "v")
	mustHave(t, d.VolumeRemoveArgs("v"), "volume", "rm", "-f", "v")
	mustHave(t, d.RemoveContainerArgs("c"), "rm", "-f", "c")
	mustHave(t, d.KillArgs("c"), "kill", "c")
	mustHave(t, d.OOMInspectArgs("c"), "inspect", "--format", "{{.State.OOMKilled}}", "c")
	mustHave(t, d.ImageInspectArgs("python:3.14-slim"), "image", "inspect", "python:3.14-slim")
	mustHave(t, d.ImagePullArgs("python:3.14-slim"), "pull", "python:3.14-slim")
}

func containsScript(args []string, needle string) bool {
	for _, arg := range args {
		if strings.Contains(arg, needle) {
			return true
		}
	}
	return false
}
