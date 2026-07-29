#pragma once

#include <cstdint>
#include <unordered_map>
#include <unordered_set>
#include <utility>
#include <vector>

#include "graph.h"

struct Route {
    std::vector<int64_t> node_ids;
    double total_distance     = 0.0;  // physical length, metres
    double total_time_minutes = 0.0;  // total_distance / 83.33 (walking ~5 km/h)
    bool found = false;
    // Length-weighted average score per criterion along the route.
    // Indices: 0=historic, 1=water, 2=green, 3=lively
    double criterion_scores[4] = {0.0, 0.0, 0.0, 0.0};
};

// Hash for directed edge pairs used in the penalty set.
struct EdgePairHash {
    std::size_t operator()(const std::pair<int64_t, int64_t>& p) const noexcept {
        std::size_t h1 = std::hash<int64_t>{}(p.first);
        std::size_t h2 = std::hash<int64_t>{}(p.second);
        return h1 ^ (h2 * 0x9e3779b97f4a7c15ULL + (h1 << 6) + (h1 >> 2));
    }
};
using PenaltySet = std::unordered_set<std::pair<int64_t, int64_t>, EdgePairHash>;

class RouteFinder {
public:
    explicit RouteFinder(const Graph& graph);

    Route findShortestRoute(int64_t start, int64_t end);

    // Finds one interesting route.
    // penalised: edges from previous routes receive a gamma-fold cost multiplier,
    // steering the search away from already-used corridors.
    // gamma is adaptive: computed in findKInterestingRoutes as 2*N+1 where N is
    // the number of edges in the shortest path.
    Route findInterestingRoute(int64_t start, int64_t end,
                               const std::vector<double>& weights,
                               double max_distance,
                               const PenaltySet& penalised = PenaltySet{},
                               double gamma = 50.0);

    // Finds k diverse interesting routes in a single call.
    // Each successive route penalises edges used by earlier ones so that
    // the results cover genuinely different parts of the city.
    // budgets: per-route physical distance limits (metres); 0 = auto (2x shortest).
    std::vector<Route> findKInterestingRoutes(int64_t start, int64_t end,
                                              const std::vector<double>& weights,
                                              const std::vector<double>& budgets,
                                              int k);

private:
    const Graph& graph_;

    Route reconstructRoute(
        int64_t start, int64_t end,
        const std::unordered_map<int64_t, int64_t>& prev) const;
};
