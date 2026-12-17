// Package filelock takes exclusive locks on files, which the system drops when their holder dies.
package filelock

// Lock blocks until it holds an exclusive lock on path, creating the file if needed.
func Lock(path string) (unlock func(), err error) {
	unlock, _, err = lock(path, true)
	return unlock, err
}

// TryLock takes an exclusive lock on path, creating the file if needed, or gives up when another holds it
// (held false, err nil).
func TryLock(path string) (unlock func(), held bool, err error) {
	return lock(path, false)
}
