package members

import (
	"fmt"
	"time"
)

func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}

	ttl, err := time.ParseDuration(c.SessionTTL)
	if err != nil || ttl < time.Minute || ttl > 30*24*time.Hour {
		return fmt.Errorf("sessionTTL must be between 1 minute and 30 days")
	}

	if c.PasswordMemory < 8*1024 || c.PasswordMemory > 256*1024 {
		return fmt.Errorf("passwordMemory must be between 8192 and 262144 KiB")
	}

	if c.PasswordTime < 1 || c.PasswordTime > 6 {
		return fmt.Errorf("passwordTime must be between 1 and 6")
	}

	if c.PasswordThreads < 1 || c.PasswordThreads > 4 {
		return fmt.Errorf("passwordThreads must be between 1 and 4")
	}

	return nil
}
