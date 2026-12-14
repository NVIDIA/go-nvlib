/*
 * Copyright (c) 2021, NVIDIA CORPORATION.  All rights reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package nvpci

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	ga100PmcID = uint32(0x170000a1)
)

func TestNvpci(t *testing.T) {
	nvpci, err := NewMockNvpci()
	require.Nil(t, err, "Error creating NewMockNvpci")
	defer nvpci.Cleanup()

	err = nvpci.AddMockA100("0000:80:05.1", 0, nil)
	require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

	devices, err := nvpci.GetGPUs()
	require.Nil(t, err, "Error getting GPUs")
	require.Equal(t, 1, len(devices), "Wrong number of GPU devices")
	require.Equal(t, 1, len(devices[0].Resources), "Wrong number GPU resources found")
	require.Equal(t, "0000:80:05.1", devices[0].Address, "Wrong Address found for device")
	require.Equal(t, 0, devices[0].NumaNode, "Wrong NUMA node found for device")

	config, err := devices[0].Config.Read()
	require.Nil(t, err, "Error reading config")
	require.Equal(t, devices[0].Vendor, config.GetVendorID(), "Vendor IDs do not match")
	require.Equal(t, devices[0].Device, config.GetDeviceID(), "Device IDs do not match")
	require.Equal(t, "nvidia", devices[0].Driver, "Wrong driver detected for device")
	require.Equal(t, 20, devices[0].IommuGroup, "Wrong iommu_group detected for device")

	capabilities, err := config.GetPCICapabilities()
	require.Nil(t, err, "Error getting PCI capabilities")
	require.Equal(t, 0, len(capabilities.Standard), "Wrong number of standard PCI capabilities")
	require.Equal(t, 0, len(capabilities.Extended), "Wrong number of extended PCI capabilities")

	resource0 := devices[0].Resources[0]
	bar0, err := resource0.OpenRW()
	require.Nil(t, err, "Error opening bar0")
	defer func() {
		err := bar0.Close()
		if err != nil {
			t.Errorf("Error closing bar0: %v", err)
		}
	}()
	require.Equal(t, int(resource0.End-resource0.Start+1), bar0.Len())
	require.Equal(t, ga100PmcID, bar0.Read32(0))

	require.Equal(t, devices[0].SriovInfo.IsVF(), false, "Device incorrectly identified as a VF")

	device, err := nvpci.GetGPUByIndex(0)
	require.Nil(t, err, "Error getting GPU at index 0")
	require.Equal(t, "0000:80:05.1", device.Address, "Wrong Address found for device")

	_, err = nvpci.GetGPUByIndex(1)
	require.Error(t, err, "No error returned when getting GPU at invalid index")
}

func TestNvpciSubsystem(t *testing.T) {
	nvpci, err := NewMockNvpci()
	require.Nil(t, err, "Error creating NewMockNvpci")
	defer nvpci.Cleanup()

	err = nvpci.AddMockA100("0000:80:05.1", 0, nil)
	require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

	devices, err := nvpci.GetGPUs()
	require.Nil(t, err, "Error getting GPUs")
	require.Equal(t, 1, len(devices), "Wrong number of GPU devices")
	require.Equal(t, uint16(0x10de), devices[0].SubsystemVendor, "Wrong SubsystemVendor for device")
	require.Equal(t, uint16(0x16c0), devices[0].SubsystemDevice, "Wrong SubsystemDevice for device")
}

func TestNvpciSubsystemMissing(t *testing.T) {
	nvpci, err := NewMockNvpci()
	require.Nil(t, err, "Error creating NewMockNvpci")
	defer nvpci.Cleanup()

	err = nvpci.AddMockA100("0000:80:05.1", 0, nil)
	require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

	deviceDir := filepath.Join(nvpci.pciDevicesRoot, "0000:80:05.1")
	require.NoError(t, os.Remove(filepath.Join(deviceDir, "subsystem_vendor")))
	require.NoError(t, os.Remove(filepath.Join(deviceDir, "subsystem_device")))

	devices, err := nvpci.GetGPUs()
	require.Nil(t, err, "Error getting GPUs")
	require.Equal(t, 1, len(devices), "Wrong number of GPU devices")
	require.Equal(t, uint16(0), devices[0].SubsystemVendor, "SubsystemVendor should default to 0 when sysfs file is absent")
	require.Equal(t, uint16(0), devices[0].SubsystemDevice, "SubsystemDevice should default to 0 when sysfs file is absent")
}

func TestNvpciSubsystemPartial(t *testing.T) {
	testCases := []struct {
		Description     string
		RemoveFile      string
		SubsystemVendor uint16
		SubsystemDevice uint16
	}{
		{
			Description:     "subsystem_vendor missing",
			RemoveFile:      "subsystem_vendor",
			SubsystemVendor: 0,
			SubsystemDevice: 0x16c0,
		},
		{
			Description:     "subsystem_device missing",
			RemoveFile:      "subsystem_device",
			SubsystemVendor: 0x10de,
			SubsystemDevice: 0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Description, func(t *testing.T) {
			nvpci, err := NewMockNvpci()
			require.Nil(t, err, "Error creating NewMockNvpci")
			defer nvpci.Cleanup()

			err = nvpci.AddMockA100("0000:80:05.1", 0, nil)
			require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

			deviceDir := filepath.Join(nvpci.pciDevicesRoot, "0000:80:05.1")
			require.NoError(t, os.Remove(filepath.Join(deviceDir, tc.RemoveFile)))

			devices, err := nvpci.GetGPUs()
			require.Nil(t, err, "Error getting GPUs")
			require.Equal(t, 1, len(devices), "Wrong number of GPU devices")
			require.Equal(t, tc.SubsystemVendor, devices[0].SubsystemVendor, "Wrong SubsystemVendor for device")
			require.Equal(t, tc.SubsystemDevice, devices[0].SubsystemDevice, "Wrong SubsystemDevice for device")
		})
	}
}

func TestNvpciSubsystemMalformed(t *testing.T) {
	nvpci, err := NewMockNvpci()
	require.Nil(t, err, "Error creating NewMockNvpci")
	defer nvpci.Cleanup()

	err = nvpci.AddMockA100("0000:80:05.1", 0, nil)
	require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

	deviceDir := filepath.Join(nvpci.pciDevicesRoot, "0000:80:05.1")
	require.NoError(t, os.WriteFile(filepath.Join(deviceDir, "subsystem_vendor"), []byte("notanid"), 0644))

	_, err = nvpci.GetGPUs()
	require.Error(t, err, "Expected error when subsystem_vendor contents are malformed")
}

func TestNvpciIOMMUFD(t *testing.T) {
	testCases := []struct {
		Description string
		IOMMUFD     int
	}{
		{
			Description: "IOMMUFD 8",
			IOMMUFD:     8,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Description, func(t *testing.T) {
			nvpci, err := NewMockNvpci()
			require.Nil(t, err, "Error creating NewMockNvpci")
			defer nvpci.Cleanup()

			err = nvpci.AddMockA100("0000:80:05.1", 0, nil)
			require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

			devices, err := nvpci.GetGPUs()
			require.Nil(t, err, "Error getting GPUs")
			require.Equal(t, 1, len(devices), "Wrong number of GPU devices")
			require.Equal(t, "vfio8", devices[0].IommuFD, "Wrong IOMMUFD found for device")
		})
	}
}

type recordingLogger struct {
	warnings []string
}

func (l *recordingLogger) Warningf(format string, v ...interface{}) {
	l.warnings = append(l.warnings, fmt.Sprintf(format, v...))
}

func TestNvpciIOMMUFDNotBoundToVFIO(t *testing.T) {
	nvpci, err := NewMockNvpci()
	require.Nil(t, err, "Error creating NewMockNvpci")
	defer nvpci.Cleanup()

	logger := &recordingLogger{}
	nvpci.logger = logger

	err = nvpci.AddMockA100("0000:80:05.1", 0, nil)
	require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

	// A GPU that is bound to the nvidia driver has no vfio-dev directory.
	deviceDir := filepath.Join(nvpci.pciDevicesRoot, "0000:80:05.1")
	require.NoError(t, os.RemoveAll(filepath.Join(deviceDir, "vfio-dev")))

	devices, err := nvpci.GetGPUs()
	require.Nil(t, err, "Error getting GPUs")
	require.Equal(t, 1, len(devices), "Wrong number of GPU devices")
	require.Equal(t, "", devices[0].IommuFD, "IOMMUFD should be empty without a vfio-dev directory")
	require.Empty(t, logger.warnings, "No warning expected for a device without a vfio-dev directory")
}

func TestNvpciIOMMUFDEmptyVFIODev(t *testing.T) {
	nvpci, err := NewMockNvpci()
	require.Nil(t, err, "Error creating NewMockNvpci")
	defer nvpci.Cleanup()

	logger := &recordingLogger{}
	nvpci.logger = logger

	err = nvpci.AddMockA100("0000:80:05.1", 0, nil)
	require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

	deviceDir := filepath.Join(nvpci.pciDevicesRoot, "0000:80:05.1")
	require.NoError(t, os.RemoveAll(filepath.Join(deviceDir, "vfio-dev", "vfio8")))

	devices, err := nvpci.GetGPUs()
	require.Nil(t, err, "Error getting GPUs")
	require.Equal(t, 1, len(devices), "Wrong number of GPU devices")
	require.Equal(t, "", devices[0].IommuFD, "IOMMUFD should be empty without a vfio device entry")
	require.Equal(t, []string{"unable to detect IOMMU FD for 0000:80:05.1: no iommufd device found"}, logger.warnings)
}

func TestNvpciNUMANode(t *testing.T) {
	testCases := []struct {
		Description string
		NumaNode    int
	}{
		{
			Description: "Numa Node -1",
			NumaNode:    -1,
		},
		{
			Description: "Numa Node 0",
			NumaNode:    0,
		},
		{
			Description: "Numa Node 1",
			NumaNode:    1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Description, func(t *testing.T) {
			nvpci, err := NewMockNvpci()
			require.Nil(t, err, "Error creating NewMockNvpci")
			defer nvpci.Cleanup()

			err = nvpci.AddMockA100("0000:80:05.1", tc.NumaNode, nil)
			require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

			devices, err := nvpci.GetGPUs()
			require.Nil(t, err, "Error getting GPUs")
			require.Equal(t, 1, len(devices), "Wrong number of GPU devices")
			require.Equal(t, tc.NumaNode, devices[0].NumaNode, "Wrong NUMA node found for device")
		})
	}
}

func TestNvpciSRIOV(t *testing.T) {
	testCases := []struct {
		Description string
		Sriov       *SriovInfo
	}{
		{
			Description: "sriov set",
			Sriov: &SriovInfo{
				PhysicalFunction: &SriovPhysicalFunction{
					TotalVFs: 32,
					NumVFs:   16,
				},
			},
		},
		{
			Description: "sriov not set",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Description, func(t *testing.T) {
			nvpci, err := NewMockNvpci()
			require.Nil(t, err, "Error creating NewMockNvpci")
			defer nvpci.Cleanup()

			err = nvpci.AddMockA100("0000:80:05.1", 0, tc.Sriov)
			require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

			gpus, err := nvpci.GetGPUs()
			require.Nil(t, err, "Error getting GPUs")
			require.Equal(t, 1, len(gpus), "Wrong number of GPU devices")

			devices, err := nvpci.GetAllDevices()
			require.Nil(t, err, "Error getting devices")

			if tc.Sriov != nil {
				require.Len(t, devices, int(tc.Sriov.PhysicalFunction.NumVFs)+1, "Expected number of devices to be NumVFs +1(PF)")

				require.Equal(t, false, gpus[0].SriovInfo.IsVF(), "GPU should not be marked as VF")
				require.Equal(t, true, gpus[0].SriovInfo.IsPF(), "GPU should be marked as PF")
				require.NotNil(t, gpus[0].SriovInfo, "SriovInfo should not be set to nil")
				require.NotNil(t, gpus[0].SriovInfo.PhysicalFunction, "SriovInfo.PhysicalFunction should not be set to nil")
				require.Equal(t, uint64(32), gpus[0].SriovInfo.PhysicalFunction.TotalVFs, "Wrong number of total VFs")
				require.Equal(t, uint64(16), gpus[0].SriovInfo.PhysicalFunction.NumVFs, "Wrong number of num VFs")
				require.Nil(t, gpus[0].SriovInfo.VirtualFunction, "VirtualFunction should be set to nil")
				for i := 1; i < int(tc.Sriov.PhysicalFunction.NumVFs); i++ {
					require.Equal(t, true, devices[i].SriovInfo.IsVF(), "Device should be marked as VF")
					require.Equal(t, false, devices[i].SriovInfo.IsPF(), "Device should not be marked as PF")
					require.Equal(t, gpus[0], devices[i].SriovInfo.VirtualFunction.PhysicalFunction, "VFs PhysicalFunction should be equal only GPU in the system")
				}
			} else {
				require.Equal(t, len(gpus), len(devices), "When no SRIOV specified number of GPUs should equal number of devices")

				require.Equal(t, false, gpus[0].SriovInfo.IsVF(), "GPU should not be marked as VF")
				require.Equal(t, false, gpus[0].SriovInfo.IsPF(), "GPU should not be marked as PF")
				require.Equal(t, SriovInfo{}, gpus[0].SriovInfo, "SriovInfo should be empty")
			}
		})
	}
}

func TestNvpciReadsTheConfiguredPCIDatabase(t *testing.T) {
	mock, err := NewMockNvpci()
	require.Nil(t, err, "Error creating NewMockNvpci")
	defer mock.Cleanup()

	err = mock.AddMockA100("0000:80:05.1", 0, nil)
	require.Nil(t, err, "Error adding Mock A100 device to MockNvpci")

	// WithFilePath puts this path ahead of the distro locations, so the name
	// below wins wherever the test runs. Without the option being passed on,
	// the name comes from the host's pci.ids or the embedded snapshot.
	const deviceName = "Device named by the configured database"
	pcidb := filepath.Join(t.TempDir(), "pci.ids")
	err = os.WriteFile(
		pcidb,
		[]byte("10de  NVIDIA Corporation\n\t20bf  "+deviceName+"\n"),
		0o600,
	)
	require.Nil(t, err, "Error writing the pci.ids file")

	devices, err := New(
		WithPCIDevicesRoot(mock.pciDevicesRoot),
		WithPCIDatabasePath(pcidb),
	).GetGPUs()
	require.Nil(t, err, "Error getting GPUs")
	require.Equal(t, 1, len(devices), "Wrong number of GPU devices")
	require.Equal(t, deviceName, devices[0].DeviceName, "Device name did not come from the configured database")
}
