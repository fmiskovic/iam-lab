# Keycloak with one extra provider: "Condition - network zone" (src/). The jar is built and
# unit-tested in the first stage, so you don't need Java or Maven installed.
FROM maven:3.9.12-eclipse-temurin-21 AS build
WORKDIR /build
COPY pom.xml .
RUN mvn -B -q dependency:go-offline
COPY src ./src
RUN mvn -B -q package

FROM quay.io/keycloak/keycloak:26.8.2
COPY --from=build /build/target/network-zone-condition.jar /opt/keycloak/providers/
