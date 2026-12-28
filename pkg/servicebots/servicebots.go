// Copyright 2026 The Pluma Authors
//  All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package servicebots names the bots of the service that are bots like any
// other, with a token and a process of their own, unlike the ones the server
// answers for itself (pkg/inlinebots).
package servicebots

// Bot is a bot of the service.
type Bot struct {
	Id       int64
	Username string
	Name     string
}

// Round turns a video into a round video message (app/ops/roundbot,
// docs/ops/round-video-bot.md). z_pluma-round-bot.sql makes its account; the
// id is among those of the service accounts, after the inline bots'.
var Round = Bot{Id: 1000104, Username: "round", Name: "Round Video"}
