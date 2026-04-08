package envfile

import (
	"bufio"
	"os"
	"strings"
	"sync"
)

var once sync.Once

func Load(path string) error {
	var loadErr error
	once.Do(func() {
		file, err := os.Open(path)
		if err != nil {
			if os.IsNotExist(err) {
				return
			}
			loadErr = err
			return
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) != 2 {
				continue
			}
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])
			value = strings.Trim(value, `"'`)
			if _, exists := os.LookupEnv(key); exists {
				continue
			}
			if err := os.Setenv(key, value); err != nil {
				loadErr = err
				return
			}
		}
		if err := scanner.Err(); err != nil {
			loadErr = err
		}
	})

	return loadErr
}
