//go:build unix

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const appID = 65532

func prepare(dir string, uid, gid int) (result error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if dir == "" || abs == string(filepath.Separator) {
		return errors.New("QUIZ_DATA_DIR must be a dedicated application directory")
	}
	root, err := os.Open(string(filepath.Separator))
	if err != nil {
		return err
	}
	for _, name := range strings.Split(strings.TrimPrefix(abs, string(filepath.Separator)), string(filepath.Separator)) {
		flags := unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
		fd, err := unix.Openat(int(root.Fd()), name, flags, 0)
		if errors.Is(err, syscall.ENOENT) {
			if err := unix.Mkdirat(int(root.Fd()), name, 0o700); err != nil && !errors.Is(err, syscall.EEXIST) {
				return errors.Join(err, root.Close())
			}
			fd, err = unix.Openat(int(root.Fd()), name, flags, 0)
		}
		closeErr := root.Close()
		if err != nil {
			return errors.Join(err, closeErr)
		}
		root = os.NewFile(uintptr(fd), name)
		if closeErr != nil {
			return errors.Join(closeErr, root.Close())
		}
	}
	defer func() { result = errors.Join(result, root.Close()) }()
	return secure(root, uid, gid)
}

func secure(f *os.File, uid, gid int) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("%s: could not inspect file ownership", f.Name())
	}
	mode := fs.FileMode(0o700)
	if !info.IsDir() {
		if !info.Mode().IsRegular() || stat.Nlink != 1 {
			return fmt.Errorf("%s: refusing special or hard-linked file", f.Name())
		}
		mode = 0o600
	}
	if int(stat.Uid) != uid || int(stat.Gid) != gid {
		if err := f.Chown(uid, gid); err != nil {
			return err
		}
	}
	if info.Mode()&(fs.ModePerm|fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky) != mode {
		if err := f.Chmod(mode); err != nil {
			return err
		}
	}
	if !info.IsDir() {
		return nil
	}
	entries, err := f.ReadDir(-1)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("%s/%s: expected regular file or directory", f.Name(), entry.Name())
		}
		// Resolve one component against the open parent, never through a symlink.
		fd, err := unix.Openat(int(f.Fd()), entry.Name(), unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		child := os.NewFile(uintptr(fd), filepath.Join(f.Name(), entry.Name()))
		if err := errors.Join(secure(child, uid, gid), child.Close()); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if os.Geteuid() == 0 {
		// Probes must not walk or change the live server's data directory.
		if len(os.Args) != 2 || os.Args[1] != "-healthcheck" {
			dir := os.Getenv("QUIZ_DATA_DIR")
			if dir == "" {
				dir = "/appdata"
			}
			if err := prepare(dir, appID, appID); err != nil {
				log.Fatalf("prepare data directory %s: %v", dir, err)
			}
		}
		if err := syscall.Setgroups(nil); err != nil {
			log.Fatal("drop supplementary groups: ", err)
		}
		if err := syscall.Setgid(appID); err != nil {
			log.Fatal("drop group privileges: ", err)
		}
		if err := syscall.Setuid(appID); err != nil {
			log.Fatal("drop root privileges: ", err)
		}
	}
	syscall.Umask(0o077)
	log.Fatal(syscall.Exec("/app/quiz", append([]string{"/app/quiz"}, os.Args[1:]...), os.Environ()))
}
