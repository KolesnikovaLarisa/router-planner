#pragma once

#include <cstddef>
#include <vector>

// Analytic Hierarchy Process (AHP) — Saaty's method.
// Accepts an NxN pairwise comparison matrix (Saaty scale 1-9).
class AHP {
public:
    explicit AHP(const std::vector<std::vector<double>>& matrix);

    // Normalize columns, average rows -> priority vector.
    void calculatePriorityVector();

    // Compute consistency ratio (CR = CI / RI).
    void calculateConsistencyRatio();

    // CR < 0.1
    bool isConsistent() const;

    std::vector<double> getWeights() const;
    double getConsistencyRatio() const;

private:
    size_t n_;
    std::vector<std::vector<double>> matrix_;
    std::vector<double> weights_;
    double cr_;
    bool computed_;

    static double getRI(size_t n);
};
