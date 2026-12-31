package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func describeVersion(options ...string) (string, error) {
	args := []string{"describe", "--tags", "--match=v[0-9]*.[0-9]*.[0-9]*", "--exclude=*-*"}
	cmd := exec.Command("git", append(args, options...)...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func run(cmd *exec.Cmd) error {
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func goCommand(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOOS=windows", "GOARCH="+runtime.GOARCH, "CGO_ENABLED=0")
	return cmd
}

func build(dir, description string) error {
	resource, err := versionResource(description, runtime.GOARCH)
	if err != nil {
		return err
	}
	// Goのリンカーが読み込む.sysoはビルド中だけパッケージ直下に置く。
	syso, err := os.OpenFile(filepath.Join(dir, "version_windows.syso"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer os.Remove(syso.Name())
	if _, err := syso.Write(resource); err != nil {
		syso.Close()
		return err
	}
	if err := syso.Close(); err != nil {
		return err
	}
	// 同じタグのソースから同じexeを作れるよう、GoのGit情報の埋め込みを無効にする。
	cmd := goCommand(dir, "build", "-mod=readonly", "-buildvcs=false", "-trimpath",
		"-ldflags", "-s -w -H windowsgui", "-o", "unclipper.exe", ".")
	return run(cmd)
}

func copyGoLicense(dir string) error {
	cmd := goCommand(dir, "env", "GOROOT")
	cmd.Stderr = os.Stderr
	root, err := cmd.Output()
	if err != nil {
		return err
	}
	license, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(root)), "LICENSE"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "GO-LICENSE.txt"), license, 0644)
}

func buildLocal() error {
	description, err := describeVersion("--long", "--dirty")
	if err != nil {
		return err
	}
	return build(".", description)
}

func release() error {
	tag, err := describeVersion("--exact-match")
	if err != nil {
		return fmt.Errorf("expected a release tag vX.Y.Z on HEAD: %w", err)
	}
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("dist", "release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	source := filepath.Join(dir, "source.tar")
	if err := run(exec.Command("git", "archive", "--format=tar", "--output="+source, "HEAD")); err != nil {
		return err
	}
	if err := run(exec.Command("tar", "-xf", source, "-C", dir)); err != nil {
		return err
	}
	if err := build(dir, tag); err != nil {
		return err
	}
	if err := copyGoLicense(dir); err != nil {
		return fmt.Errorf("copy Go license: %w", err)
	}

	zip := filepath.Join(dir, "release.zip")
	exe := filepath.Join(dir, "unclipper.exe")
	goLicense := filepath.Join(dir, "GO-LICENSE.txt")
	if err := run(exec.Command("git", "archive", "--format=zip", "--output="+zip, "--add-file="+exe,
		"--add-file="+goLicense, "HEAD", "README.md", "LICENSE", "third-party-licenses/")); err != nil {
		return err
	}
	output := filepath.Join("dist", "Unclipper_"+tag+".zip")
	if err := os.Rename(zip, output); err != nil {
		return err
	}
	fmt.Println(filepath.ToSlash(output))
	return nil
}

func main() {
	var err error
	switch {
	case len(os.Args) == 1:
		err = buildLocal()
	case len(os.Args) == 2 && os.Args[1] == "release":
		err = release()
	default:
		log.Fatal("usage: go run ./scripts/build [release]")
	}
	if err != nil {
		log.Fatal(err)
	}
}
