package gitinfo_test

import (
	"fmt"
	"io/fs"
	"log"

	"github.com/pgmig/gitinfo"
)

func ExampleConfig_Read() {
	packages, err := fs.Sub(resources, "testdata/sql")
	if err != nil {
		log.Fatal(err)
	}
	var cfg gitinfo.Config
	info, err := cfg.Read(packages, "pkg1")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(info.Package, info.Version)
	// Output: pkg1 v1.0
}
