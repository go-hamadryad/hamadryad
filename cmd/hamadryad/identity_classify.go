package main

// Win32 error codes (winerror.h) that mean "this call, or this information
// class, is not available here", as opposed to a transient failure.
const (
	errorInvalidFunction  = 1   // ERROR_INVALID_FUNCTION: the file system does not implement it
	errorNotSupported     = 50  // ERROR_NOT_SUPPORTED
	errorInvalidParameter = 87  // ERROR_INVALID_PARAMETER: the class is unknown (older Windows)
	errorProcNotFound     = 127 // ERROR_PROC_NOT_FOUND: no such export in kernel32
)

// fileIDUnsupported reports whether a Win32 error from the FILE_ID_INFO query
// says the 128-bit id cannot be had on this system or file system, so that the
// 64-bit index may name the lock instead. Any other error (a sharing violation,
// an I/O error, a network hiccup) is not a reason to switch: the same directory
// would be named by the 64-bit index in this run and by the 128-bit id in
// another, and the two runs would lock different files. It is pure (no Win32
// call) so that it is tested on every platform.
func fileIDUnsupported(code uintptr) bool {
	switch code {
	case errorInvalidFunction, errorNotSupported, errorInvalidParameter, errorProcNotFound:
		return true
	}
	return false
}
