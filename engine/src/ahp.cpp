#include "ahp.h"

#include <numeric>
#include <stdexcept>

AHP::AHP(const std::vector<std::vector<double>>& matrix)
    : n_(matrix.size()), matrix_(matrix), weights_(n_, 0.0), cr_(0.0), computed_(false) {
    if (n_ == 0) {
        throw std::invalid_argument("matrix must not be empty");
    }
    for (const auto& row : matrix_) {
        if (row.size() != n_) {
            throw std::invalid_argument("matrix must be square");
        }
    }
}

void AHP::calculatePriorityVector() {
    // Суммы столбцов.
    std::vector<double> colSum(n_, 0.0);
    for (size_t j = 0; j < n_; ++j) {
        for (size_t i = 0; i < n_; ++i) {
            colSum[j] += matrix_[i][j];
        }
    }

    // Нормализованная матрица и строчные средние.
    weights_.assign(n_, 0.0);
    for (size_t i = 0; i < n_; ++i) {
        for (size_t j = 0; j < n_; ++j) {
            weights_[i] += matrix_[i][j] / colSum[j];
        }
        weights_[i] /= static_cast<double>(n_);
    }

    computed_ = true;
}

void AHP::calculateConsistencyRatio() {
    if (!computed_) {
        calculatePriorityVector();
    }

    // Произведение A * w
    std::vector<double> aw(n_, 0.0);
    for (size_t i = 0; i < n_; ++i) {
        for (size_t j = 0; j < n_; ++j) {
            aw[i] += matrix_[i][j] * weights_[j];
        }
    }

    // lambda_max = среднее (A*w)_i / w_i
    double lambdaMax = 0.0;
    for (size_t i = 0; i < n_; ++i) {
        lambdaMax += aw[i] / weights_[i];
    }
    lambdaMax /= static_cast<double>(n_);

    double ci = (lambdaMax - static_cast<double>(n_)) / (static_cast<double>(n_) - 1.0);
    double ri = getRI(n_);

    cr_ = (ri == 0.0) ? 0.0 : ci / ri;
}

bool AHP::isConsistent() const {
    return cr_ < 0.1;
}

std::vector<double> AHP::getWeights() const {
    return weights_;
}

double AHP::getConsistencyRatio() const {
    return cr_;
}

double AHP::getRI(size_t n) {
    static const double table[] = {
        0.0,   // 1
        0.0,   // 2
        0.58,  // 3
        0.90,  // 4
        1.12,  // 5
        1.24,  // 6
        1.32,  // 7
        1.41,  // 8
        1.45,  // 9
        1.49   // 10
    };
    if (n < 1 || n > 10) {
        return 1.49;
    }
    return table[n - 1];
}
