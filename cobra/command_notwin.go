// Copyright 2013-2023 The Cobra Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build !windows
// +build !windows

package cobra

// preExecHook is where Windows refuses to run a command line application
// that was started by double clicking it in Explorer; other platforms have
// nothing to do. Upstream keeps a nil function variable here and tests it at
// the call site; a plain function needs no guard.
func preExecHook(*Command) {}
