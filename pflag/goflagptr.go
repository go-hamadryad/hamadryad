package pflag

import "time"

// GoFlagPointer returns a pointer to the value's storage, for CopyToGoFlagSet
// of pflag/goflag (upstream's CopyToGoFlagSet type-switches on these unexported
// types, which another package cannot name). The method is reached only through
// an interface in pflag/goflag, so the linker drops it from a program that does
// not link that package; pflag's init references none of them.
func (s *stringValue) GoFlagPointer() any { return (*string)(s) }

// GoFlagPointer: see stringValue.GoFlagPointer.
func (i *intValue) GoFlagPointer() any { return (*int)(i) }

// GoFlagPointer: see stringValue.GoFlagPointer.
func (i *int64Value) GoFlagPointer() any { return (*int64)(i) }

// GoFlagPointer: see stringValue.GoFlagPointer.
func (i *uintValue) GoFlagPointer() any { return (*uint)(i) }

// GoFlagPointer: see stringValue.GoFlagPointer.
func (i *uint64Value) GoFlagPointer() any { return (*uint64)(i) }

// GoFlagPointer: see stringValue.GoFlagPointer.
func (d *durationValue) GoFlagPointer() any { return (*time.Duration)(d) }

// GoFlagPointer: see stringValue.GoFlagPointer.
func (f *float64Value) GoFlagPointer() any { return (*float64)(f) }
