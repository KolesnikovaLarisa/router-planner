#pragma once

#include <cstdint>
#include <functional>
#include <map>
#include <string>
#include <unordered_map>
#include <vector>

#include "json.hpp"

struct Node {
    int64_t id;
    double lat;
    double lon;
    std::map<std::string, std::string> tags;
};

struct Edge {
    int64_t from;
    int64_t to;
    double distance;
    double historic_score;   // 0.0-1.0
    double water_score;      // 0.0-1.0
    double green_score;      // 0.0-1.0
    double lively_score;     // 0.0-1.0
};

class Graph {
public:
    void addNode(const Node& node);
    void addEdge(const Edge& edge);
    const std::vector<std::pair<int64_t, Edge>>& getNeighbors(int64_t node_id) const;
    void loadFromJson(const nlohmann::json& j);
    const Node* getNode(int64_t node_id) const;
    std::size_t size() const;

    // Iterate over all edges (each undirected edge is visited once per direction).
    void forEachEdge(const std::function<void(const Edge&)>& fn) const;

private:
    std::unordered_map<int64_t, Node> nodes_;
    std::unordered_map<int64_t, std::vector<std::pair<int64_t, Edge>>> adj_;
    static const std::vector<std::pair<int64_t, Edge>> empty_;
};
