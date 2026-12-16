package main

import (
	"time"

	laravel "go.laravel.com"

	"app/bootstrap"
)

func main() {
	// Every time the app reads from Postgres or writes to a client is UTC
	// ("…Z" in JSON, as the API has always answered). The database driver
	// reads timestamptz in the process's zone, so on a developer's machine
	// outside UTC the API would answer "+05:00" times; the production image
	// has no zone database and is UTC already.
	time.Local = time.UTC
	laravel.Run(bootstrap.Options())
}
