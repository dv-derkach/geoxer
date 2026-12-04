# Геокодер Photon (komoot/photon). Индекс готовит services/photon/build-index.sh из выгрузки OSM
# (data/region.osm.pbf) через временный Nominatim и кладёт в том photon (/photon/photon_data).
FROM eclipse-temurin:21-jre
ARG PHOTON_VERSION=1.3.0
RUN apt-get update && apt-get install -y --no-install-recommends wget && rm -rf /var/lib/apt/lists/* \
 && wget -q -O /photon.jar https://github.com/komoot/photon/releases/download/${PHOTON_VERSION}/photon-${PHOTON_VERSION}.jar
WORKDIR /photon
EXPOSE 2322
ENTRYPOINT ["java", "-Xmx1g", "-jar", "/photon.jar"]
CMD ["serve", "-data-dir", "/photon", "-listen-ip", "0.0.0.0", "-listen-port", "2322", "-default-language", "ru"]
