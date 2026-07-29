cmake_minimum_required(VERSION 3.14)
project(route_engine LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

if(WIN32)
  set(CMAKE_CXX_FLAGS "${CMAKE_CXX_FLAGS} -std=c++17")
endif()

include_directories(include)

add_executable(route_engine
    src/main.cpp
    src/graph.cpp
    src/ahp.cpp
    src/dijkstra.cpp
)

add_executable(test_ahp
    tests/test_ahp.cpp
    src/ahp.cpp
)

add_executable(test_dijkstra
    tests/test_dijkstra.cpp
    src/dijkstra.cpp
    src/graph.cpp
    src/ahp.cpp
)
