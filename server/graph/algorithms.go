package graph

// Tarjan's SCC algorithm
func tarjanSCC(adj map[int64][]int64, allNodes map[int64]bool) [][]int64 {
	var (
		index   int
		stack   []int64
		onStack = make(map[int64]bool)
		indices = make(map[int64]int)
		lowlink = make(map[int64]int)
		visited = make(map[int64]bool)
		sccs    [][]int64
	)

	var strongConnect func(v int64)
	strongConnect = func(v int64) {
		indices[v] = index
		lowlink[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true
		visited[v] = true

		for _, w := range adj[v] {
			if !visited[w] {
				strongConnect(w)
				if lowlink[w] < lowlink[v] {
					lowlink[v] = lowlink[w]
				}
			} else if onStack[w] {
				if indices[w] < lowlink[v] {
					lowlink[v] = indices[w]
				}
			}
		}

		if lowlink[v] == indices[v] {
			var scc []int64
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				scc = append(scc, w)
				if w == v {
					break
				}
			}
			sccs = append(sccs, scc)
		}
	}

	for node := range allNodes {
		if !visited[node] {
			strongConnect(node)
		}
	}

	return sccs
}

// PageRank algorithm for file importance
func pageRank(edges map[string][]string, allFiles map[string]bool, iterations int, damping float64) map[string]float64 {
	n := float64(len(allFiles))
	if n == 0 {
		return nil
	}

	scores := make(map[string]float64)
	initial := 1.0 / n
	for file := range allFiles {
		scores[file] = initial
	}

	for iter := 0; iter < iterations; iter++ {
		newScores := make(map[string]float64)
		for file := range allFiles {
			newScores[file] = (1.0 - damping) / n
		}

		for src, targets := range edges {
			if len(targets) == 0 {
				continue
			}
			share := scores[src] / float64(len(targets))
			for _, tgt := range targets {
				newScores[tgt] += damping * share
			}
		}

		scores = newScores
	}

	return scores
}
