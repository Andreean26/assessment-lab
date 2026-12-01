package sandbox

import (
	"path/filepath"
	"strconv"
)

// Language is a code_submissions.code_language value.
type Language string

const (
	Python     Language = "PYTHON"
	JavaScript Language = "JAVASCRIPT"
	Go         Language = "GO"
	Java       Language = "JAVA"
)

// Images are the pinned runtime/build images from the specification. Production
// mirrors these into Artifact Registry and pins them by digest in deployment.
var imageByLanguage = map[Language]string{
	Python:     "python:3.14-slim",
	JavaScript: "node:24-alpine",
	Go:         "golang:1.26-alpine",
	Java:       "eclipse-temurin:21-jdk-alpine",
}

// ParseLanguage validates a snapshot language.
func ParseLanguage(raw string) (Language, bool) {
	language := Language(raw)
	_, ok := imageByLanguage[language]
	return language, ok
}

// Image returns the runtime/build image for a language.
func Image(l Language) (string, bool) {
	image, ok := imageByLanguage[l]
	return image, ok
}

// SourceFile is the file name written into the source volume.
func SourceFile(l Language) string {
	switch l {
	case Python:
		return "main.py"
	case JavaScript:
		return "main.js"
	case Go:
		return "main.go"
	case Java:
		return "Main.java"
	default:
		return ""
	}
}

// Docker builds docker CLI argument vectors. It never runs anything.
type Docker struct {
	Binary    string
	Host      string
	TLSVerify bool
	CertPath  string
}

// NewDocker returns a Docker CLI builder.
func NewDocker(binary, host string, tlsVerify bool, certPath string) *Docker {
	if binary == "" {
		binary = "docker"
	}
	return &Docker{Binary: binary, Host: host, TLSVerify: tlsVerify, CertPath: certPath}
}

// BinaryName is the executable used with exec.Command.
func (d *Docker) BinaryName() string { return d.Binary }

func (d *Docker) prefix() []string {
	args := []string{"--host", d.Host}
	if d.TLSVerify {
		args = append(args,
			"--tlsverify",
			"--tlscacert", filepath.Join(d.CertPath, "ca.pem"),
			"--tlscert", filepath.Join(d.CertPath, "cert.pem"),
			"--tlskey", filepath.Join(d.CertPath, "key.pem"),
		)
	}
	return args
}

func (d *Docker) with(sub ...string) []string {
	return append(d.prefix(), sub...)
}

// isolationArgs is the shared sandbox profile. nonRoot selects 65534:65534;
// build and source-writer containers run as root only because they must write
// the root-owned Docker volume, still with every capability dropped.
func isolationArgs(name, memory, cpus string, pids int, tmpfsSize string, nonRoot, autoRemove bool) []string {
	args := []string{
		"--name", name,
		"--interactive",
		"--network", "none",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--read-only",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=" + tmpfsSize,
		"--memory", memory,
		"--memory-swap", memory,
		"--cpus", cpus,
		"--pids-limit", strconv.Itoa(pids),
	}
	if autoRemove {
		args = append(args, "--rm")
	}
	if nonRoot {
		args = append(args, "--user", "65534:65534")
	}
	return args
}

// RunSpec describes one test-case execution container.
type RunSpec struct {
	Language       Language
	Name           string
	SourceVolume   string
	ArtifactVolume string
}

// RunArgs is `docker run` for one test case. Interpreted languages mount the
// source volume read-only at /work; compiled languages mount the build artifact
// volume read-only at /out. Test input is written to stdin by the caller.
func (d *Docker) RunArgs(s RunSpec) []string {
	image, ok := Image(s.Language)
	if !ok {
		return nil
	}
	args := isolationArgs(s.Name, "256m", "0.5", 64, "16m", true, false)
	if s.SourceVolume != "" {
		args = append(args, "-v", s.SourceVolume+":/work:ro")
	}
	if s.ArtifactVolume != "" {
		args = append(args, "-v", s.ArtifactVolume+":/out:ro")
	}
	args = append(args, image)
	args = append(args, runCommand(s.Language)...)
	return d.with(append([]string{"run"}, args...)...)
}

func runCommand(l Language) []string {
	switch l {
	case Python:
		return []string{"python3", "-B", "-I", "/work/main.py"}
	case JavaScript:
		return []string{"node", "/work/main.js"}
	case Go:
		return []string{"/out/program"}
	case Java:
		return []string{
			"java",
			"-XX:+UseSerialGC",
			"-Xms32m",
			"-Xmx128m",
			"-XX:ActiveProcessorCount=1",
			// CICompilerCount=1 is only accepted with tiered compilation off.
			"-XX:-TieredCompilation",
			"-XX:CICompilerCount=1",
			"-cp", "/out",
			"Main",
		}
	default:
		return nil
	}
}

// BuildSpec describes the compile-once container for GO and JAVA.
type BuildSpec struct {
	Language       Language
	Name           string
	ArtifactVolume string
}

// BuildArgs is `docker run` for the isolated build container. Source code is
// fed through stdin; the fixed shell script writes it to /tmp and compiles the
// artifact into the writable /out volume.
func (d *Docker) BuildArgs(s BuildSpec) []string {
	image, ok := Image(s.Language)
	if !ok {
		return nil
	}
	args := isolationArgs(s.Name, "512m", "1", 128, "64m", false, true)
	args = append(args, "-v", s.ArtifactVolume+":/out")
	if s.Language == Go {
		args = append(args, "-e", "GOMAXPROCS=1")
	}
	args = append(args,
		image,
		"sh", "-c", buildScript(s.Language),
	)
	return d.with(append([]string{"run"}, args...)...)
}

func buildScript(l Language) string {
	switch l {
	case Go:
		// The artifact volume backs the Go build cache and $WORK so a small
		// tmpfs is enough and compilation does not run out of memory-backed
		// space. The build container runs as root precisely to write it.
		return `set -eu
mkdir -p /out/.cache /out/.gopath /out/.tmp /tmp/src
cat > /tmp/src/main.go
cd /tmp/src
GOMAXPROCS=1 CGO_ENABLED=0 GOTOOLCHAIN=local GOCACHE=/out/.cache GOPATH=/out/.gopath GOTMPDIR=/out/.tmp TMPDIR=/out/.tmp HOME=/tmp go mod init main >/dev/null 2>&1 || true
GOMAXPROCS=1 CGO_ENABLED=0 GOTOOLCHAIN=local GOCACHE=/out/.cache GOPATH=/out/.gopath GOTMPDIR=/out/.tmp TMPDIR=/out/.tmp HOME=/tmp go build -trimpath -buildvcs=false -o /out/program .
`
	case Java:
		return `set -eu
mkdir -p /tmp/src
cat > /tmp/src/Main.java
javac -encoding UTF-8 -d /out /tmp/src/Main.java
`
	default:
		return ""
	}
}

// SourceSpec describes the helper container that writes interpreted source
// into a Docker volume without consuming the test-case stdin.
type SourceSpec struct {
	Language     Language
	Name         string
	SourceVolume string
}

// SourceArgs is `docker run` for the fixed source writer. Source is fed through
// stdin; the command is a constant per language.
func (d *Docker) SourceArgs(s SourceSpec) []string {
	image, ok := Image(s.Language)
	if !ok {
		return nil
	}
	args := isolationArgs(s.Name, "128m", "0.5", 32, "16m", false, true)
	args = append(args,
		"-v", s.SourceVolume+":/work",
		image,
		"sh", "-c", "cat > /work/"+SourceFile(s.Language),
	)
	return d.with(append([]string{"run"}, args...)...)
}

// ImageInspectArgs checks whether an image is already present.
func (d *Docker) ImageInspectArgs(image string) []string {
	return d.with("image", "inspect", image)
}

// ImagePullArgs pulls a missing runtime image. Pulling is kept outside the
// 10-second compilation budget so a cold dind cannot consume submission
// attempts.
func (d *Docker) ImagePullArgs(image string) []string {
	return d.with("pull", image)
}

// VersionArgs checks that the daemon answers.
func (d *Docker) VersionArgs() []string {
	return d.with("version", "--format", "{{.Server.Version}}")
}

// VolumeCreateArgs creates a named volume.
func (d *Docker) VolumeCreateArgs(name string) []string {
	return d.with("volume", "create", name)
}

// VolumeRemoveArgs force-removes a named volume.
func (d *Docker) VolumeRemoveArgs(name string) []string {
	return d.with("volume", "rm", "-f", name)
}

// RemoveContainerArgs force-removes a container.
func (d *Docker) RemoveContainerArgs(name string) []string {
	return d.with("rm", "-f", name)
}

// KillArgs sends SIGKILL to a container.
func (d *Docker) KillArgs(name string) []string {
	return d.with("kill", name)
}

// OOMInspectArgs reads State.OOMKilled for a stopped container.
func (d *Docker) OOMInspectArgs(name string) []string {
	return d.with("inspect", "--format", "{{.State.OOMKilled}}", name)
}
