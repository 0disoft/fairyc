cmake_minimum_required(VERSION 3.25)
project(FairyConsumer LANGUAGES C)

find_package(FairyC CONFIG REQUIRED)
add_executable(consumer consumer.c)
target_link_libraries(consumer PRIVATE FairyC::Exports)

get_target_property(kind FairyC::Exports TYPE)
if(kind STREQUAL "SHARED_LIBRARY")
  set_target_properties(consumer PROPERTIES INSTALL_RPATH "$ORIGIN")
  install(IMPORTED_RUNTIME_ARTIFACTS FairyC::Exports LIBRARY DESTINATION bin)
endif()
install(TARGETS consumer RUNTIME DESTINATION bin)
