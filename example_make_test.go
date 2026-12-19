package gitinfo_test

import (
	"fmt"
	"log"

	"github.com/pgmig/gitinfo"
)

func ExampleConfig_Make() {
	cfg := gitinfo.Config{Root: "sql"}
	info, err := cfg.Make("pkg1")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(info.Package, info.Version)
}
