// Package commands holds gitura's console commands and their schedule.
package commands

import laravel "go.laravel.com"

// All lists the console commands.
var All = []laravel.Command{
	&AdmitUsers{},
	&PruneIdleUsers{},
	&VAPIDKeys{},
}
