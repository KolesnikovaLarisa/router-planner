#include "dijkstra.h"

#include <iostream>
#include <vector>

static void printRoute(const Route& route) {
    if (!route.found) {
        std::cout << "  Route not found" << std::endl;
        return;
    }
    std::cout << "  Path: ";
    for (size_t i = 0; i < route.node_ids.size(); ++i) {
        if (i > 0) std::cout << " -> ";
        std::cout << route.node_ids[i];
    }
    std::cout << "\n  Distance: " << route.total_distance << "m" << std::endl;
}

static void report(int n, bool passed) {
    std::cout << "Test " << n << (passed ? " PASSED" : " FAILED") << std::endl;
}

//
//  Graph layout (A=1, B=2, C=3, F=6, D=4, E=5, G=7, H=8):
//
//  Path 1:  A(1) --100m-- B(2) --100m-- C(3) --100m-- F(6)   scores=0
//  Path 2:  A(1) --120m-- D(4) --120m-- E(5) --120m-- F(6)   historic=0.5, water=0.5
//  Path 3:  A(1) --200m-- G(7) --200m-- H(8) --200m-- F(6)   all scores=1.0
//
//  Coordinates (1 deg ≈ 111 000 m):
//    A(1): (  0.000,  0.0000)   F(6): (0.000, 0.0027)  ← ~300 m apart
//    B(2): (  0.000,  0.0009)   C(3): (0.000, 0.0018)
//    D(4): (  0.0005, 0.0009)   E(5): (0.0005, 0.0018)
//    G(7): ( -0.001,  0.0009)   H(8): (-0.001, 0.0018)
//
//  Budget cutoff check for path 3 at max_dist=500 m:
//    A→G  new_phys=200, haversine(G,F)≈229 m → 200+229=429 ≤ 500  (G survives)
//    G→H  new_phys=400, haversine(H,F)≈149 m → 400+149=549 > 500  (H pruned) ✓
//
//  Composite cost with weights=[0.5, 0.5, 0, 0]  (discount factor = 0.5):
//    Path 1: 300 × (1 - 0.5×0.00) = 300 × 1.00 = 300 m
//    Path 2: 360 × (1 - 0.5×0.50) = 360 × 0.75 = 270 m  ← cheapest
//    Path 3: 600 × (1 - 0.5×1.00) = 600 × 0.50 = 300 m
//

static Graph buildTestGraph() {
    Graph g;

    g.addNode({1,  0.000,  0.0000, {}});  // A
    g.addNode({2,  0.000,  0.0009, {}});  // B
    g.addNode({3,  0.000,  0.0018, {}});  // C
    g.addNode({4,  0.0005, 0.0009, {}});  // D
    g.addNode({5,  0.0005, 0.0018, {}});  // E
    g.addNode({6,  0.000,  0.0027, {}});  // F (end)
    g.addNode({7, -0.001,  0.0009, {}});  // G
    g.addNode({8, -0.001,  0.0018, {}});  // H

    auto makeEdge = [](int64_t from, int64_t to, double dist,
                       double hs, double ws, double gs, double ls) {
        Edge e;
        e.from = from; e.to = to; e.distance = dist;
        e.historic_score = hs; e.water_score = ws;
        e.green_score    = gs; e.lively_score = ls;
        return e;
    };

    // Path 1: A→B→C→F, 100m each, all scores 0
    g.addEdge(makeEdge(1, 2, 100.0, 0.0, 0.0, 0.0, 0.0));
    g.addEdge(makeEdge(2, 3, 100.0, 0.0, 0.0, 0.0, 0.0));
    g.addEdge(makeEdge(3, 6, 100.0, 0.0, 0.0, 0.0, 0.0));

    // Path 2: A→D→E→F, 120m each, historic=0.5, water=0.5
    // composite: 360 * (1 - 0.50*0.50) = 360 * 0.75 = 270
    g.addEdge(makeEdge(1, 4, 120.0, 0.5, 0.5, 0.0, 0.0));
    g.addEdge(makeEdge(4, 5, 120.0, 0.5, 0.5, 0.0, 0.0));
    g.addEdge(makeEdge(5, 6, 120.0, 0.5, 0.5, 0.0, 0.0));

    // Path 3: A→G→H→F, 200m each, all scores 1.0
    // composite: 600 * (1 - 0.50*1.0) = 600 * 0.50 = 300
    g.addEdge(makeEdge(1, 7, 200.0, 1.0, 1.0, 1.0, 1.0));
    g.addEdge(makeEdge(7, 8, 200.0, 1.0, 1.0, 1.0, 1.0));
    g.addEdge(makeEdge(8, 6, 200.0, 1.0, 1.0, 1.0, 1.0));

    return g;
}

// Test 1: findShortest → path 1 (300 m).
static bool test1() {
    Graph g = buildTestGraph();
    RouteFinder rf(g);

    Route r = rf.findShortestRoute(1, 6);
    printRoute(r);

    if (!r.found) return false;
    if (r.node_ids != std::vector<int64_t>{1, 2, 3, 6}) return false;
    if (r.total_distance != 300.0) return false;

    return true;
}

// Test 2: findInteresting(weights=[0.5,0.5,0,0], max=500) → path 2 (360 m).
// Path 3 (600 m) is pruned by budget (600 > 500).
// path 2 composite 270 < path 1 composite 300 → path 2 wins.
static bool test2() {
    Graph g = buildTestGraph();
    RouteFinder rf(g);

    std::vector<double> weights = {0.5, 0.5, 0.0, 0.0};
    Route r = rf.findInterestingRoute(1, 6, weights, 500.0);
    printRoute(r);

    if (!r.found) return false;
    if (r.node_ids != std::vector<int64_t>{1, 4, 5, 6}) return false;

    return true;
}

// Test 3: findInteresting(weights=[0.5,0.5,0,0], max=1000) → path 2 (360 m).
// All three paths are within budget. Virtual costs:
//   path 1 = 300, path 2 = 270, path 3 = 300.
// Path 2 has the lowest virtual cost and wins, even though path 3 is more
// attractive: its longer physical length (600 m) makes it more expensive in
// virtual units than the moderately attractive but shorter path 2.
static bool test3() {
    Graph g = buildTestGraph();
    RouteFinder rf(g);

    std::vector<double> weights = {0.5, 0.5, 0.0, 0.0};
    Route r = rf.findInterestingRoute(1, 6, weights, 1000.0);
    printRoute(r);

    if (!r.found) return false;
    if (r.node_ids != std::vector<int64_t>{1, 4, 5, 6}) return false;

    return true;
}

// Test 4: findInteresting(weights=[0,0,0,0], max=500) → path 1 (shortest).
// Zero attractiveness → cost = distance; path 1 at 300 m wins.
static bool test4() {
    Graph g = buildTestGraph();
    RouteFinder rf(g);

    std::vector<double> weights = {0.0, 0.0, 0.0, 0.0};
    Route interesting = rf.findInterestingRoute(1, 6, weights, 500.0);
    Route shortest    = rf.findShortestRoute(1, 6);
    printRoute(interesting);

    if (!interesting.found) return false;
    if (interesting.node_ids != shortest.node_ids) return false;

    return true;
}

int main() {
    report(1, test1());
    report(2, test2());
    report(3, test3());
    report(4, test4());
    return 0;
}
