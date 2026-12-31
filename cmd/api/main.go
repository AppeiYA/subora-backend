// Subora API.
//
// The API reference is rendered by Scalar at /api/v1/docs from the OpenAPI 3
// specification embedded in the docs package.
package main

import app "github.com/AppeiYA/subora-backend/internal"

func main() {
	launchApp := app.NewApp()
	err := launchApp.Run()
	if err != nil {
		panic(err)
	}
}
