#include <iostream>
#include <string>

#include "ahp.h"
#include "dijkstra.h"
#include "graph.h"
#include "json.hpp"

using json = nlohmann::json;

static json routeToJson(const Route& route) {
    json j;
    j["found"]        = route.found;
    j["path"]         = route.found ? json(route.node_ids) : json::array();
    j["distance"]     = route.total_distance;
    j["time_minutes"] = route.total_time_minutes;
    j["criterion_scores"] = {
        route.criterion_scores[0],
        route.criterion_scores[1],
        route.criterion_scores[2],
        route.criterion_scores[3]
    };
    return j;
}

static json makeError(const std::string& msg) {
    json j;
    j["error"] = msg;
    return j;
}

int main() {
    json input;
    try {
        std::cin >> input;
    } catch (const std::exception& e) {
        std::cout << makeError(std::string("Failed to parse input JSON: ") + e.what()).dump() << std::endl;
        return 1;
    }

    Graph graph;
    try {
        graph.loadFromJson(input.at("graph"));
    } catch (const std::exception& e) {
        std::cout << makeError(std::string("Failed to load graph: ") + e.what()).dump() << std::endl;
        return 1;
    }

    int64_t startNode = 0;
    int64_t endNode   = 0;
    std::string mode;
    try {
        startNode = input.at("start_node").get<int64_t>();
        endNode   = input.at("end_node").get<int64_t>();
        mode      = input.at("mode").get<std::string>();
    } catch (const std::exception& e) {
        std::cout << makeError(std::string("Missing required field: ") + e.what()).dump() << std::endl;
        return 1;
    }

    RouteFinder finder(graph);

    if (mode == "shortest") {
        Route route = finder.findShortestRoute(startNode, endNode);

        json output;
        output["route"] = routeToJson(route);
        std::cout << output.dump(2) << std::endl;

    } else if (mode == "interesting") {
        std::vector<std::vector<double>> matrix;
        try {
            for (const auto& row : input.at("comparison_matrix")) {
                matrix.push_back(row.get<std::vector<double>>());
            }
        } catch (const std::exception& e) {
            std::cout << makeError(std::string("Missing comparison_matrix: ") + e.what()).dump() << std::endl;
            return 1;
        }

        double maxDistance = input.value("max_distance", 0.0);
        int    k           = input.value("k", 1);

        std::vector<double> budgets;
        if (input.contains("budgets") && input["budgets"].is_array()) {
            budgets = input["budgets"].get<std::vector<double>>();
        }

        AHP ahp(matrix);
        ahp.calculatePriorityVector();
        ahp.calculateConsistencyRatio();

        auto   weights = ahp.getWeights();
        double cr      = ahp.getConsistencyRatio();

        json output;
        output["weights"]           = weights;
        output["consistency_ratio"] = cr;
        output["warning"]           = ahp.isConsistent() ? "" : "Inconsistent matrix";

        if (k > 1) {
            auto routes = finder.findKInterestingRoutes(startNode, endNode, weights, budgets, k);
            output["routes"] = json::array();
            for (const auto& r : routes) {
                output["routes"].push_back(routeToJson(r));
            }
        } else {
            Route route = finder.findInterestingRoute(startNode, endNode, weights, maxDistance);
            output["route"] = routeToJson(route);
        }

        std::cout << output.dump(2) << std::endl;

    } else if (mode == "validate") {
        std::vector<std::vector<double>> matrix;
        try {
            for (const auto& row : input.at("comparison_matrix")) {
                matrix.push_back(row.get<std::vector<double>>());
            }
        } catch (const std::exception& e) {
            std::cout << makeError(std::string("Missing comparison_matrix: ") + e.what()).dump() << std::endl;
            return 1;
        }

        AHP ahp(matrix);
        ahp.calculatePriorityVector();
        ahp.calculateConsistencyRatio();

        json output;
        output["weights"]           = ahp.getWeights();
        output["consistency_ratio"] = ahp.getConsistencyRatio();
        output["warning"]           = ahp.isConsistent() ? "" : "Inconsistent matrix";
        std::cout << output.dump(2) << std::endl;

    } else {
        std::cout << makeError("Unknown mode: " + mode).dump() << std::endl;
        return 1;
    }

    return 0;
}
