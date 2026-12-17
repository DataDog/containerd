//go:build linux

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
	"testing"

	"github.com/containerd/containerd/v2/pkg/testutil"
	"github.com/containerd/continuity/sysx"
	"github.com/stretchr/testify/require"
)

func requireOwner(t *testing.T, path string, expected User) os.FileInfo {
	t.Helper()
	info, err := os.Lstat(path)
	require.NoError(t, err)
	stat := info.Sys().(*syscall.Stat_t)
	require.Equal(t, expected, User{Uid: stat.Uid, Gid: stat.Gid}, path)
	return info
}

// A copy of a volume from a snapshot that the snapshotter already mapped has
// host owners. ShiftBackFromHost must restore the container owners, as if the
// snapshot had not been mapped, so that an idmapped bind mount maps them once.
func TestShiftBackFromHost(t *testing.T) {
	testutil.RequiresRoot(t)
	root := t.TempDir()
	// The volume directory itself, like /var/run/s6 with mode 2775.
	require.NoError(t, os.Chmod(root, 0775|os.ModeSetgid))
	require.NoError(t, os.Lchown(root, 100000, 200000))
	file := filepath.Join(root, "file")
	require.NoError(t, os.WriteFile(file, nil, 0644))
	require.NoError(t, os.Lchown(file, 100100, 200005))
	binary := filepath.Join(root, "binary")
	require.NoError(t, os.WriteFile(binary, []byte("executable"), 0755))
	require.NoError(t, os.Lchown(binary, 100000, 200000))
	require.NoError(t, os.Chmod(binary, 0755|os.ModeSetuid|os.ModeSetgid))
	setTestCapabilityWithRoot(t, binary, 100000)
	link := filepath.Join(root, "link")
	require.NoError(t, os.Symlink(file, link))
	require.NoError(t, os.Lchown(link, 100000, 200000))
	// An owner outside the mapping is left unchanged.
	unmapped := filepath.Join(root, "unmapped")
	require.NoError(t, os.WriteFile(unmapped, nil, 0644))
	require.NoError(t, os.Lchown(unmapped, 7, 8))

	require.NoError(t, ShiftBackFromHost(root, testCapabilityMap()))

	info := requireOwner(t, root, User{Uid: 0, Gid: 0})
	require.Equal(t, os.ModeSetgid, info.Mode()&os.ModeSetgid)
	requireOwner(t, file, User{Uid: 100, Gid: 5})
	info = requireOwner(t, binary, User{Uid: 0, Gid: 0})
	require.Equal(t, os.ModeSetuid|os.ModeSetgid, info.Mode()&(os.ModeSetuid|os.ModeSetgid))
	caps, err := sysx.LGetxattr(binary, fileCapabilityXattr)
	require.NoError(t, err)
	// The capability is scoped back to container root. The kernel stores a
	// revision 3 capability whose root is UID 0 as revision 2, its equivalent.
	require.Equal(t, testCapability(capRevision2, 0), caps)
	requireOwner(t, link, User{Uid: 0, Gid: 0})
	requireOwner(t, unmapped, User{Uid: 7, Gid: 8})

	// Shifting back again changes nothing: container IDs are not host IDs.
	require.NoError(t, ShiftBackFromHost(root, testCapabilityMap()))
	requireOwner(t, file, User{Uid: 100, Gid: 5})
}

// ShiftBackFromHost undoes ChownToHost.
func TestShiftBackFromHostRoundTrip(t *testing.T) {
	testutil.RequiresRoot(t)
	root := t.TempDir()
	file := filepath.Join(root, "file")
	require.NoError(t, os.WriteFile(file, nil, 0644))
	require.NoError(t, os.Lchown(file, 42, 43))
	require.NoError(t, ChownToHost(root, testCapabilityMap()))
	requireOwner(t, file, User{Uid: 100042, Gid: 200043})
	require.NoError(t, ShiftBackFromHost(root, testCapabilityMap()))
	requireOwner(t, file, User{Uid: 42, Gid: 43})
}
