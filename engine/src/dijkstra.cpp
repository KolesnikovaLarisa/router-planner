#include "dijkstra.h"

#include <algorithm>
#include <cmath>
#include <limits>
#include <queue>
#include <unordered_map>

RouteFinder::RouteFinder(const Graph& graph) : graph_(graph) {}

// Расстояние по формуле Хаверсина между двумя узлами графа (в метрах).
static double haversine(const Node& a, const Node& b) {
    constexpr double kR       = 6371000.0;
    constexpr double kDeg2Rad = M_PI / 180.0;
    double dLat = (b.lat - a.lat) * kDeg2Rad;
    double dLon = (b.lon - a.lon) * kDeg2Rad;
    double sinA = std::sin(dLat / 2);
    double sinO = std::sin(dLon / 2);
    double q = sinA * sinA +
               std::cos(a.lat * kDeg2Rad) * std::cos(b.lat * kDeg2Rad) * sinO * sinO;
    return kR * 2.0 * std::atan2(std::sqrt(q), std::sqrt(1.0 - q));
}

Route RouteFinder::reconstructRoute(
    int64_t start, int64_t end,
    const std::unordered_map<int64_t, int64_t>& prev) const {

    Route route;
    if (prev.find(end) == prev.end() && start != end) {
        route.found = false;
        return route;
    }

    std::vector<int64_t> path;
    for (int64_t cur = end; cur != -1; ) {
        path.push_back(cur);
        auto it = prev.find(cur);
        if (it == prev.end()) break;
        cur = it->second;
    }
    std::reverse(path.begin(), path.end());

    route.node_ids = path;
    route.found = true;
    route.total_distance = 0.0;
    double score_acc[4] = {0.0, 0.0, 0.0, 0.0};

    for (size_t i = 0; i + 1 < path.size(); ++i) {
        for (const auto& [neighbor_id, edge] : graph_.getNeighbors(path[i])) {
            if (neighbor_id == path[i + 1]) {
                route.total_distance  += edge.distance;
                score_acc[0] += edge.distance * edge.historic_score;
                score_acc[1] += edge.distance * edge.water_score;
                score_acc[2] += edge.distance * edge.green_score;
                score_acc[3] += edge.distance * edge.lively_score;
                break;
            }
        }
    }

    if (route.total_distance > 0.0) {
        for (int c = 0; c < 4; ++c) {
            route.criterion_scores[c] = score_acc[c] / route.total_distance;
        }
    }

    route.total_time_minutes = route.total_distance / 83.33;

    return route;
}

Route RouteFinder::findShortestRoute(int64_t start, int64_t end) {
    using PQEntry = std::pair<double, int64_t>;
    std::priority_queue<PQEntry, std::vector<PQEntry>, std::greater<>> pq;
    std::unordered_map<int64_t, double> dist;
    std::unordered_map<int64_t, int64_t> prev;

    dist[start] = 0.0;
    prev[start] = -1;
    pq.push({0.0, start});

    while (!pq.empty()) {
        auto [d, u] = pq.top();
        pq.pop();

        if (u == end) break;
        if (d > dist[u]) continue;

        for (const auto& [neighbor_id, edge] : graph_.getNeighbors(u)) {
            double nd = d + edge.distance;
            auto it = dist.find(neighbor_id);
            if (it == dist.end() || nd < it->second) {
                dist[neighbor_id] = nd;
                prev[neighbor_id] = u;
                pq.push({nd, neighbor_id});
            }
        }
    }

    return reconstructRoute(start, end, prev);
}

Route RouteFinder::findInterestingRoute(int64_t start, int64_t end,
                                        const std::vector<double>& weights,
                                        double max_distance,
                                        const PenaltySet& penalised,
                                        double gamma) {
    // Автобюджет: если не задан, допускается до 2x длины кратчайшего маршрута.
    if (max_distance <= 0.0) {
        Route s = findShortestRoute(start, end);
        if (!s.found) return s;
        max_distance = 2.0 * s.total_distance;
    }

    using PQEntry = std::pair<double, int64_t>;
    std::priority_queue<PQEntry, std::vector<PQEntry>, std::greater<>> pq;
    std::unordered_map<int64_t, double> cost_dist;
    std::unordered_map<int64_t, double> phys_dist;
    std::unordered_map<int64_t, int64_t> prev;

    const Node* endNode = graph_.getNode(end);

    cost_dist[start] = 0.0;
    phys_dist[start] = 0.0;
    prev[start]      = -1;
    pq.push({0.0, start});

    while (!pq.empty()) {
        auto [d, u] = pq.top();
        pq.pop();

        if (u == end) break;
        if (d > cost_dist[u]) continue;

        for (const auto& [neighbor_id, edge] : graph_.getNeighbors(u)) {
            double new_phys = phys_dist[u] + edge.distance;

            // Бюджетное отсечение: отбрасываем v, если нижняя оценка физического расстояния превышает бюджет.
            if (endNode) {
                const Node* vNode = graph_.getNode(neighbor_id);
                if (vNode) {
                    double remaining = haversine(*vNode, *endNode);
                    if (new_phys + remaining > max_distance) continue;
                }
            }

            // Привлекательность = w0*historic + w1*water + w2*green + w3*lively
            // Стоимость = distance * (1 - attractiveness/2):
            //   attractiveness=0 -> стоимость = полная физическая длина
            //   attractiveness=1 -> стоимость = половина физической длины
            // Коэффициент 1/2 — максимальная скидка: даже идеально привлекательное
            // ребро стоит не менее половины своей длины, что предотвращает
            // зацикливание алгоритма вблизи привлекательных участков.
            double attractiveness = 0.0;
            if (weights.size() > 0) attractiveness += weights[0] * edge.historic_score;
            if (weights.size() > 1) attractiveness += weights[1] * edge.water_score;
            if (weights.size() > 2) attractiveness += weights[2] * edge.green_score;
            if (weights.size() > 3) attractiveness += weights[3] * edge.lively_score;
            double edge_cost = edge.distance * (1.0 - 0.5 * attractiveness);
            if (edge_cost < 1e-9) edge_cost = 1e-9;

            // Штраф: стоимость рёбер из предыдущих маршрутов увеличивается в gamma раз.
            // gamma = 2*N+1 (N — число рёбер кратчайшего маршрута), что гарантирует:
            // одно штрафное ребро стоит дороже всего кратчайшего маршрута.
            // Алгоритм предпочтёт обходной путь, не затрагивая проверку бюджета.
            if (!penalised.empty() && penalised.count({u, neighbor_id})) {
                edge_cost *= gamma;
            }

            double new_cost = d + edge_cost;
            auto it = cost_dist.find(neighbor_id);
            if (it == cost_dist.end() || new_cost < it->second) {
                cost_dist[neighbor_id] = new_cost;
                phys_dist[neighbor_id] = new_phys;
                prev[neighbor_id]      = u;
                pq.push({new_cost, neighbor_id});
            }
        }
    }

    return reconstructRoute(start, end, prev);
}

std::vector<Route> RouteFinder::findKInterestingRoutes(
    int64_t start, int64_t end,
    const std::vector<double>& weights,
    const std::vector<double>& budgets,
    int k) {

    // Кратчайший маршрут нужен для вычисления автобюджетов
    // и адаптивного коэффициента штрафа gamma.
    Route shortest = findShortestRoute(start, end);
    if (!shortest.found) return {};
    double shortest_dist = shortest.total_distance;

    // Адаптивный коэффициент штрафа: штрафное ребро должно стоить дороже
    // всего кратчайшего маршрута (в виртуальных единицах), чтобы алгоритм
    // обходил его при наличии любой альтернативы.
    //
    // Условие:  gamma * cost_min(ребро) > shortest_dist
    //   cost_min(ребро) = d_ребро * 0.5  (максимально привлекательное ребро)
    //   d_ребро ~ shortest_dist / N      (N — число рёбер кратчайшего маршрута)
    //
    // Следовательно:  gamma > 2 * N
    // Используем gamma = 2*N + 1 для выполнения строгого неравенства.
    const int N     = std::max(1, static_cast<int>(shortest.node_ids.size()) - 1);
    const double gamma = 2.0 * static_cast<double>(N) + 1.0;

    // Множители бюджетов по умолчанию для трёх уровней.
    constexpr double kMults[] = {2.0, 2.5, 3.5};
    std::vector<double> effective(k);
    for (int i = 0; i < k; i++) {
        double b = (i < static_cast<int>(budgets.size())) ? budgets[i] : 0.0;
        if (b > 0.0) {
            effective[i] = b;
        } else {
            effective[i] = kMults[i < 3 ? i : 2] * shortest_dist;
        }
    }

    PenaltySet penalised;
    std::vector<Route> results;

    for (int i = 0; i < k; i++) {
        Route route = findInterestingRoute(start, end, weights, effective[i], penalised, gamma);
        if (!route.found) break;
        results.push_back(route);

        // Вносим все рёбра найденного маршрута в множество штрафных для следующей итерации.
        for (std::size_t j = 0; j + 1 < route.node_ids.size(); ++j) {
            penalised.insert({route.node_ids[j],     route.node_ids[j + 1]});
            penalised.insert({route.node_ids[j + 1], route.node_ids[j]    });
        }
    }

    return results;
}
