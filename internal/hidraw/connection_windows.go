package hidraw

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	cfgmgr               = windows.NewLazySystemDLL("cfgmgr32.dll")
	getInterfaceProperty = cfgmgr.NewProc("CM_Get_Device_Interface_PropertyW")
	locateNode           = cfgmgr.NewProc("CM_Locate_DevNodeW")
	getNodeProperty      = cfgmgr.NewProc("CM_Get_DevNode_PropertyW")

	instanceID = windows.DEVPROPKEY{
		FmtID: windows.DEVPROPGUID{Data1: 0x78c34fc8, Data2: 0x104a, Data3: 0x4aca, Data4: [8]byte{0x9e, 0xa4, 0x52, 0x4d, 0x52, 0x99, 0x6e, 0x57}},
		PID:   256,
	}
	lastArrival = windows.DEVPROPKEY{
		FmtID: windows.DEVPROPGUID{Data1: 0x83da6326, Data2: 0x97a6, Data3: 0x4088, Data4: [8]byte{0x94, 0x53, 0xa1, 0x92, 0x3f, 0x57, 0x3b, 0x29}},
		PID:   102,
	}
)

// Connection identifies one plugging of the keyboard. The path alone is the same
// after a replug on the same port, so the arrival date is added.
type Connection string

// Connection is empty if Windows does not report the arrival date.
func (d *Device) Connection() Connection {
	arrival, err := arrivalDate(d.path)
	if err != nil {
		return ""
	}
	return Connection(fmt.Sprintf("%s@%d", d.path, arrival.Nanoseconds()))
}

func arrivalDate(path string) (windows.Filetime, error) {
	var date windows.Filetime
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return date, err
	}
	var id [windows.MAX_PATH]uint16
	var kind uint32
	size := uint32(unsafe.Sizeof(id))
	if err := configError(getInterfaceProperty.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&instanceID)),
		uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&size)), 0)); err != nil {
		return date, fmt.Errorf("HID instance: %w", err)
	}
	if windows.DEVPROPTYPE(kind) != windows.DEVPROP_TYPE_STRING {
		return date, errors.New("HID instance: unexpected type")
	}
	var node uint32
	if err := configError(locateNode.Call(uintptr(unsafe.Pointer(&node)), uintptr(unsafe.Pointer(&id)), 0)); err != nil {
		return date, fmt.Errorf("HID node: %w", err)
	}
	size = uint32(unsafe.Sizeof(date))
	if err := configError(getNodeProperty.Call(uintptr(node), uintptr(unsafe.Pointer(&lastArrival)),
		uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&date)), uintptr(unsafe.Pointer(&size)), 0)); err != nil {
		return date, fmt.Errorf("HID arrival: %w", err)
	}
	if windows.DEVPROPTYPE(kind) != windows.DEVPROP_TYPE_FILETIME || size != uint32(unsafe.Sizeof(date)) || date == (windows.Filetime{}) {
		return date, errors.New("HID arrival: unexpected value")
	}
	return date, nil
}

func configError(result, _ uintptr, _ error) error {
	if windows.CONFIGRET(result) != windows.CR_SUCCESS {
		return windows.CONFIGRET(result)
	}
	return nil
}
