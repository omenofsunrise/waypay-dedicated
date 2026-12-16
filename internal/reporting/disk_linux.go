package reporting

import "syscall"

func init() {
	diskUsage = func() *capacity {
		var fs syscall.Statfs_t
		if syscall.Statfs("/", &fs) != nil || fs.Bsize <= 0 || fs.Blocks == 0 || fs.Bfree > fs.Blocks {
			return nil
		}
		return &capacity{Used: (fs.Blocks - fs.Bfree) * uint64(fs.Bsize), Total: fs.Blocks * uint64(fs.Bsize)}
	}
}
