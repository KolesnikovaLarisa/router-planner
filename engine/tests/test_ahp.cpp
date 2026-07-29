#include "ahp.h"

#include <cmath>
#include <iostream>
#include <vector>

static bool approxEqual(double a, double b, double eps = 0.02) {
    return std::fabs(a - b) < eps;
}

static void report(int n, bool passed) {
    std::cout << "Test " << n << (passed ? " PASSED" : " FAILED") << std::endl;
}

// Build a ratio matrix from slider values: m[i][j] = s[i] / s[j].
static std::vector<std::vector<double>> ratioMatrix(const std::vector<double>& s) {
    size_t n = s.size();
    std::vector<std::vector<double>> m(n, std::vector<double>(n));
    for (size_t i = 0; i < n; ++i)
        for (size_t j = 0; j < n; ++j)
            m[i][j] = s[i] / s[j];
    return m;
}

// Test 1: sliders [9,3,1,5] -> weights approx [0.50, 0.17, 0.06, 0.28].
static bool test1() {
    auto m = ratioMatrix({9.0, 3.0, 1.0, 5.0});

    AHP ahp(m);
    ahp.calculatePriorityVector();
    ahp.calculateConsistencyRatio();

    auto w = ahp.getWeights();
    if (w.size() != 4) return false;
    if (!approxEqual(w[0], 0.50)) return false;
    if (!approxEqual(w[1], 0.17)) return false;
    if (!approxEqual(w[2], 0.06)) return false;
    if (!approxEqual(w[3], 0.28)) return false;

    return true;
}

// Test 2: sliders [5,5,5,5] -> all weights approx 0.25.
static bool test2() {
    auto m = ratioMatrix({5.0, 5.0, 5.0, 5.0});

    AHP ahp(m);
    ahp.calculatePriorityVector();
    ahp.calculateConsistencyRatio();

    auto w = ahp.getWeights();
    if (w.size() != 4) return false;
    for (double wi : w)
        if (!approxEqual(wi, 0.25)) return false;

    return true;
}

// Test 3: CR < 0.1 for both ratio matrices (perfectly consistent -> CR == 0).
static bool test3() {
    auto m1 = ratioMatrix({9.0, 3.0, 1.0, 5.0});
    AHP ahp1(m1);
    ahp1.calculatePriorityVector();
    ahp1.calculateConsistencyRatio();
    if (!ahp1.isConsistent()) return false;

    auto m2 = ratioMatrix({5.0, 5.0, 5.0, 5.0});
    AHP ahp2(m2);
    ahp2.calculatePriorityVector();
    ahp2.calculateConsistencyRatio();
    if (!ahp2.isConsistent()) return false;

    return true;
}

int main() {
    report(1, test1());
    report(2, test2());
    report(3, test3());
    return 0;
}
