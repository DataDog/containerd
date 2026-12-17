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

package opts

import (
	"testing"

	runtimespec "github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"
	runtime "k8s.io/cri-api/pkg/apis/runtime/v1"

	"github.com/containerd/containerd/v2/core/mount"
	"github.com/containerd/containerd/v2/internal/userns"
)

func TestNeedsOwnerShiftBack(t *testing.T) {
	podMap := userns.IDMap{
		UidMap: []runtimespec.LinuxIDMapping{{ContainerID: 0, HostID: 100000, Size: 65536}},
		GidMap: []runtimespec.LinuxIDMapping{{ContainerID: 0, HostID: 100000, Size: 65536}},
	}
	snapshotterMapped := []mount.Mount{{Type: "overlay", Options: []string{"lowerdir=/nydus/1-userns-100000/mnt-100000"}}}
	containerdMapped := []mount.Mount{{Type: "overlay", Options: []string{"lowerdir=/a", "uidmap=0:100000:65536", "gidmap=0:100000:65536"}}}
	for _, test := range []struct {
		desc     string
		idMap    userns.IDMap
		mounts   []mount.Mount
		expected bool
	}{
		{"no user namespace", userns.IDMap{}, snapshotterMapped, false},
		{"snapshotter mapped the IDs", podMap, snapshotterMapped, true},
		{"gid mapping only", userns.IDMap{GidMap: podMap.GidMap}, snapshotterMapped, true},
		{"containerd maps the IDs", podMap, containerdMapped, false},
	} {
		t.Run(test.desc, func(t *testing.T) {
			assert.Equal(t, test.expected, needsOwnerShiftBack(test.idMap, test.mounts))
		})
	}
}

func TestIDMapFromCRI(t *testing.T) {
	assert.Equal(t, userns.IDMap{}, IDMapFromCRI(nil, nil))
	idMap := IDMapFromCRI(
		[]*runtime.IDMapping{{ContainerId: 0, HostId: 100000, Length: 65536}},
		[]*runtime.IDMapping{{ContainerId: 0, HostId: 200000, Length: 65536}, {ContainerId: 70000, HostId: 300000, Length: 1}},
	)
	assert.Equal(t, []runtimespec.LinuxIDMapping{{ContainerID: 0, HostID: 100000, Size: 65536}}, idMap.UidMap)
	assert.Equal(t, []runtimespec.LinuxIDMapping{
		{ContainerID: 0, HostID: 200000, Size: 65536},
		{ContainerID: 70000, HostID: 300000, Size: 1},
	}, idMap.GidMap)
}
