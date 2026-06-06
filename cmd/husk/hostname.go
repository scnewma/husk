package main

import "math/rand/v2"

var (
	adjectives = []string{
		"brisk",
		"clever",
		"bold",
		"calm",
		"eager",
		"fuzzy",
		"golden",
		"humble",
		"jolly",
		"lucky",
		"nimble",
		"quiet",
		"rapid",
		"rugged",
		"sunny",
		"tidy",
		"vivid",
		"witty",
		"zesty",
		"cosmic",
	}

	nouns = []string{
		"badger",
		"beacon",
		"comet",
		"falcon",
		"harbor",
		"otter",
		"panda",
		"pebble",
		"raven",
		"rocket",
		"sailor",
		"spruce",
		"tiger",
		"turtle",
		"valley",
		"walnut",
		"willow",
		"wizard",
		"zephyr",
		"lantern",
	}
)

func generateHostname() string {
	ai := rand.IntN(len(adjectives))
	ni := rand.IntN(len(nouns))
	return adjectives[ai] + "-" + nouns[ni]
}
