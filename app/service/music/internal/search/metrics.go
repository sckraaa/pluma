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

package search

import "github.com/zeromicro/go-zero/core/metric"

// metricSearches counts the searches by where the answer came from.
var metricSearches = metric.NewCounterVec(&metric.CounterVecOpts{
	Namespace: "music",
	Name:      "searches_total",
	Help:      "Searches: cached (from Redis), found (by the engine), known (the registry alone, the engine slow or down), unavailable (it down, the registry with nothing), error (the database).",
	Labels:    []string{"result"},
})
