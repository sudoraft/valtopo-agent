package collector

import (
	"context"
	"unsafe"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
	"golang.org/x/sys/windows"
)

// listServices lists services with a single EnumServicesStatusEx call. mgr.OpenService asks for full access and
// fails under a virtual service account, so the start type is read with query-only access. Services that should
// start automatically but are stopped are reported as "stopped".
func listServices(ctx context.Context) ([]protocol.Service, error) {
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_ENUMERATE_SERVICE|windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, permissionAware(err)
	}
	defer windows.CloseServiceHandle(manager)
	var needed, count, resume uint32
	buffer := make([]byte, 256*1024)
	for {
		err = windows.EnumServicesStatusEx(manager, windows.SC_ENUM_PROCESS_INFO, windows.SERVICE_WIN32, windows.SERVICE_STATE_ALL,
			&buffer[0], uint32(len(buffer)), &needed, &count, &resume, nil)
		// needed is the size of the entries that did not fit, not of the whole list: the buffer grows by it and
		// the enumeration starts over.
		if err == windows.ERROR_MORE_DATA && needed > 0 && len(buffer) < maxServicesBuffer {
			buffer = make([]byte, len(buffer)+int(needed))
			resume = 0
			continue
		}
		if err != nil {
			return nil, permissionAware(err)
		}
		break
	}
	entries := unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buffer[0])), count)
	services := []protocol.Service{}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		name := windows.UTF16PtrToString(entry.ServiceName)
		// Per-user service templates (CDPUserSvc, OneSyncSvc…) never run themselves; their per-user copies do.
		if kind := entry.ServiceStatusProcess.ServiceType; kind&serviceUserOwn != 0 && kind&serviceUserInstance == 0 {
			continue
		}
		switch entry.ServiceStatusProcess.CurrentState {
		case windows.SERVICE_RUNNING:
			services = append(services, protocol.Service{Name: truncate(name, 256), State: "running"})
		case windows.SERVICE_STOPPED:
			if expectedRunning(manager, entry.ServiceName) {
				services = append(services, protocol.Service{Name: truncate(name, 256), State: "stopped"})
			}
		}
	}
	return services, nil
}

// maxServicesBuffer stops the service list buffer from growing without end.
const maxServicesBuffer = 64 << 20

// Service type flags of per-user services (winsvc.h).
const (
	serviceUserOwn      = 0x40
	serviceUserInstance = 0x80
)

// expectedRunning reports whether a stopped service should be running: it starts automatically, right at boot and
// not on a trigger. Delayed and trigger-started services (update checkers, licensing) stop by design.
func expectedRunning(manager windows.Handle, name *uint16) bool {
	service, err := windows.OpenService(manager, name, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(service)
	var needed uint32
	_ = windows.QueryServiceConfig(service, nil, 0, &needed)
	if needed == 0 {
		return false
	}
	buffer := make([]byte, needed)
	config := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buffer[0]))
	if err := windows.QueryServiceConfig(service, config, needed, &needed); err != nil {
		return false
	}
	if config.StartType != windows.SERVICE_AUTO_START {
		return false
	}
	var delayed windows.SERVICE_DELAYED_AUTO_START_INFO
	if windows.QueryServiceConfig2(service, windows.SERVICE_CONFIG_DELAYED_AUTO_START_INFO, (*byte)(unsafe.Pointer(&delayed)), uint32(unsafe.Sizeof(delayed)), &needed) == nil && delayed.IsDelayedAutoStartUp != 0 {
		return false
	}
	// SERVICE_TRIGGER_INFO starts with the number of triggers.
	triggers := make([]byte, 1024)
	switch err := windows.QueryServiceConfig2(service, windows.SERVICE_CONFIG_TRIGGER_INFO, &triggers[0], uint32(len(triggers)), &needed); {
	case err == windows.ERROR_INSUFFICIENT_BUFFER:
		return false // more triggers than fit the buffer
	case err == nil && *(*uint32)(unsafe.Pointer(&triggers[0])) > 0:
		return false
	}
	return true
}
