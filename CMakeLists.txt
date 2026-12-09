cmake_minimum_required(VERSION 3.20)
project(APREngine LANGUAGES CXX)

if(NOT WIN32)
  message(FATAL_ERROR "APR Engine yalnızca Windows için yazılmıştır (D3D11).")
endif()

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_RUNTIME_OUTPUT_DIRECTORY ${CMAKE_BINARY_DIR}/bin)
set(CMAKE_LIBRARY_OUTPUT_DIRECTORY ${CMAKE_BINARY_DIR}/bin)
set(CMAKE_ARCHIVE_OUTPUT_DIRECTORY ${CMAKE_BINARY_DIR}/lib)

if(MSVC)
  add_compile_options(/utf-8 /W4 /permissive-)
endif()

# ---- Yerel motor (DLL) ----
add_library(apr_engine SHARED
  native/src/benchmark.cpp
  native/src/adapters.cpp
  native/src/governor.h
  native/include/apr_engine.h)
target_include_directories(apr_engine PUBLIC native/include)
target_compile_definitions(apr_engine PRIVATE APR_BUILD_DLL NOMINMAX WIN32_LEAN_AND_MEAN)
target_link_libraries(apr_engine PRIVATE d3d11 dxgi d3dcompiler)

add_custom_command(TARGET apr_engine POST_BUILD
  COMMAND ${CMAKE_COMMAND} -E copy_directory
          "${CMAKE_SOURCE_DIR}/native/shaders"
          "$<TARGET_FILE_DIR:apr_engine>/shaders"
  COMMENT "HLSL dosyaları kopyalanıyor")

# ---- Konsol benchmark ----
add_executable(apr_bench native/src/bench_cli.cpp)
target_link_libraries(apr_bench PRIVATE apr_engine)

# ---- Go arayüzü ----
find_program(GO_EXE go)
if(GO_EXE)
  add_custom_target(apr_gui ALL
    COMMAND ${CMAKE_COMMAND} -E env GOOS=windows GOARCH=amd64 CGO_ENABLED=0
            "${GO_EXE}" build -trimpath -ldflags "-H=windowsgui -s -w"
            -o "$<TARGET_FILE_DIR:apr_engine>/apr_engine_gui.exe" .
    WORKING_DIRECTORY "${CMAKE_SOURCE_DIR}/go"
    DEPENDS apr_engine
    COMMENT "Go arayüzü derleniyor"
    VERBATIM)
else()
  message(WARNING "Go bulunamadı; arayüz (apr_gui) derlenmeyecek.")
endif()
