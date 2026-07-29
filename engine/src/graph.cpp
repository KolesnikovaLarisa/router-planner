#include "graph.h"

const std::vector<std::pair<int64_t, Edge>> Graph::empty_ = {};

void Graph::addNode(const Node& node) {
    nodes_[node.id] = node;
}

void Graph::addEdge(const Edge& edge) {
    adj_[edge.from].push_back({edge.to, edge});
    adj_[edge.to].push_back({edge.from, edge});
}

const std::vector<std::pair<int64_t, Edge>>& Graph::getNeighbors(int64_t node_id) const {
    auto it = adj_.find(node_id);
    if (it != adj_.end()) {
        return it->second;
    }
    return empty_;
}

void Graph::loadFromJson(const nlohmann::json& j) {
    if (j.contains("nodes") && j["nodes"].is_array()) {
        for (const auto& jn : j["nodes"]) {
            Node node;
            node.id = jn.at("id").get<int64_t>();
            node.lat = jn.at("lat").get<double>();
            node.lon = jn.at("lon").get<double>();
            if (jn.contains("tags")) {
                for (auto& [key, val] : jn["tags"].items()) {
                    node.tags[key] = val.get<std::string>();
                }
            }
            addNode(node);
        }
    }

    if (j.contains("edges") && j["edges"].is_array()) {
        for (const auto& je : j["edges"]) {
            Edge edge;
            edge.from = je.at("from").get<int64_t>();
            edge.to = je.at("to").get<int64_t>();
            edge.distance       = je.at("distance").get<double>();
            edge.historic_score = je.value("historic_score", 0.0);
            edge.water_score    = je.value("water_score",    0.0);
            edge.green_score    = je.value("green_score",    0.0);
            edge.lively_score   = je.value("lively_score",   0.0);
            adj_[edge.from].push_back({edge.to, edge});
        }
    }
}

const Node* Graph::getNode(int64_t node_id) const {
    auto it = nodes_.find(node_id);
    return (it != nodes_.end()) ? &it->second : nullptr;
}

std::size_t Graph::size() const {
    return nodes_.size();
}

void Graph::forEachEdge(const std::function<void(const Edge&)>& fn) const {
    for (const auto& [node_id, neighbors] : adj_) {
        for (const auto& [neighbor_id, edge] : neighbors) {
            fn(edge);
        }
    }
}
