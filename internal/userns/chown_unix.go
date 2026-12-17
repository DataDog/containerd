//go:build !windows

/*
   Copyright The containerd Authors.

   Licensed under the Apache License, Version 2.0 (the "License");
   you may not use this file except in compliance with the License.
   You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/

package userns

import (
	"os"
	"path/filepath"
	"syscall"
)

// ownerTranslator returns the new owner of a file from its current owner.
type ownerTranslator func(User) (User, error)

// ChownToHost changes the owner of every file under root from its container
// ID to its host ID in idMap. It fails on an owner that idMap cannot map.
func ChownToHost(root string, idMap IDMap) error {
	return chownTree(root, idMap.ToHost)
}

// ShiftBackFromHost changes the owner of every file under root that idMap
// maps from a host ID back to its container ID, and leaves other owners
// unchanged. It undoes ChownToHost on a tree whose IDs were already mapped,
// such as a copy of a snapshot that the snapshotter mapped itself.
func ShiftBackFromHost(root string, idMap IDMap) error {
	return chownTree(root, shiftBackTranslator(idMap))
}

func chownTree(root string, translate ownerTranslator) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		return chownPath(path, info, translate)
	})
}

// chownPath changes the owner of path with translate, keeping the special
// permission bits and file capabilities that chown clears.
func chownPath(path string, info os.FileInfo, translate ownerTranslator) error {
	stat := info.Sys().(*syscall.Stat_t)
	current := User{Uid: stat.Uid, Gid: stat.Gid}
	target, err := translate(current)
	if err != nil {
		return err
	}
	if target == current {
		return nil
	}
	// chown clears file capabilities. Read and translate them before changing
	// ownership, then restore them after all metadata changes.
	var caps []byte
	if info.Mode().IsRegular() {
		caps, err = remappedFileCapabilities(path, func(rootUID uint32) (uint32, error) {
			// Capability root IDs are UIDs. Keep the file's GID so that only
			// the UID translation can fail.
			root, err := translate(User{Uid: rootUID, Gid: current.Gid})
			return root.Uid, err
		})
		if err != nil {
			return err
		}
	}
	// Lchown the path so as not to dereference a symlink to a host file.
	if err := os.Lchown(path, int(target.Uid), int(target.Gid)); err != nil {
		return err
	}
	// chown clears the setuid and setgid bits: restore the special bits.
	if mode := info.Mode(); mode&os.ModeSymlink == 0 && mode&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		if err := os.Chmod(path, mode); err != nil {
			return err
		}
	}
	return restoreFileCapabilities(path, caps)
}
