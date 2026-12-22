// Eigener dunkler Kartenstil auf den Vektordaten von swisstopo (ch.swisstopo.base.vt).
// Daten: © swisstopo, kostenlose Geodaten (OGD) mit Pflicht zur Quellenangabe. Schriften und Kacheln
// kommen vom selben Host; der Server sieht nur den ungefähren Kartenausschnitt, nie die Adresse.
import type { ExpressionSpecification, FilterSpecification, StyleSpecification } from 'maplibre-gl';

export const KARTEN_HOST = 'https://vectortiles.geo.admin.ch';

/** Farben aus dem Design. */
export const FARBEN = {
  flaeche: '#14171A',
  wasser: '#253947',
  linien: '#363E46',
  ortsnamen: '#ADB7BF',
} as const;

// Etwas abgesetzte Töne für Wald, Siedlung und grosse Strassen, damit Orte und Wege lesbar bleiben.
const WALD = '#171D1B';
const SIEDLUNG = '#1A1E22';
const HAUPTSTRASSE = '#515C66';
const BAHN = '#5B6670';
const SEENAME = '#6F8DA3';

const SCHRIFT_ORT = ['Frutiger Neue Condensed Medium'];
const SCHRIFT_STADT = ['Frutiger Neue Condensed Bold'];
const SCHRIFT_SEE = ['Frutiger Neue Italic'];

const strasse = (klassen: string[]): FilterSpecification => [
  'all',
  ['==', ['geometry-type'], 'LineString'],
  ['in', ['get', 'class'], ['literal', klassen]],
  ['!=', ['get', 'brunnel'], 'tunnel'],
];

const breite = (...stufen: Array<[number, number]>): ExpressionSpecification => [
  'interpolate',
  ['exponential', 1.6],
  ['zoom'],
  ...stufen.flat(),
] as ExpressionSpecification;

/** Der Stil. Ohne `sprite`: es gibt keine Symbole, nur Linien, Flächen und Namen. */
export function kartenStil(): StyleSpecification {
  return {
    version: 8,
    name: 'stellwerk-dunkel',
    glyphs: `${KARTEN_HOST}/fonts/{fontstack}/{range}.pbf`,
    sources: {
      swisstopo: {
        type: 'vector',
        // Die Kachelliste steht hier, damit nur ein Host nötig ist (tiles.json nennt fünf).
        tiles: [`${KARTEN_HOST}/tiles/ch.swisstopo.base.vt/v1.0.0/{z}/{x}/{y}.pbf`],
        minzoom: 0,
        maxzoom: 14,
        bounds: [3.57, 44.18, 13.66, 48.88],
      },
    },
    layers: [
      { id: 'grund', type: 'background', paint: { 'background-color': FARBEN.flaeche } },
      {
        id: 'wald',
        type: 'fill',
        source: 'swisstopo',
        'source-layer': 'landcover',
        filter: ['in', ['get', 'class'], ['literal', ['forest', 'wood']]],
        paint: { 'fill-color': WALD, 'fill-antialias': false },
      },
      {
        id: 'siedlung',
        type: 'fill',
        source: 'swisstopo',
        'source-layer': 'landuse',
        filter: ['in', ['get', 'class'], ['literal', ['residential', 'suburb', 'commercial', 'industrial', 'retail']]],
        paint: { 'fill-color': SIEDLUNG },
      },
      { id: 'wasser', type: 'fill', source: 'swisstopo', 'source-layer': 'water', paint: { 'fill-color': FARBEN.wasser } },
      {
        id: 'fluss',
        type: 'line',
        source: 'swisstopo',
        'source-layer': 'waterway',
        minzoom: 8,
        filter: ['!', ['in', ['get', 'class'], ['literal', ['riverbank', 'shoreline', 'shoreline_changing_level']]]],
        layout: { 'line-cap': 'round' },
        paint: { 'line-color': FARBEN.wasser, 'line-width': breite([8, 0.6], [12, 1.4], [16, 4]) },
      },
      {
        id: 'grenze',
        type: 'line',
        source: 'swisstopo',
        'source-layer': 'boundary',
        filter: ['all', ['in', ['get', 'admin_level'], ['literal', [2, 4]]], ['!=', ['get', 'maritime'], 1]],
        paint: { 'line-color': FARBEN.linien, 'line-width': 1, 'line-dasharray': [3, 3] },
      },
      {
        id: 'strasse-klein',
        type: 'line',
        source: 'swisstopo',
        'source-layer': 'transportation',
        minzoom: 11,
        filter: strasse(['tertiary', 'minor', 'service', 'residential', 'unclassified', 'street']),
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-color': FARBEN.linien, 'line-width': breite([11, 0.4], [14, 1.2], [17, 4]) },
      },
      {
        id: 'strasse-mittel',
        type: 'line',
        source: 'swisstopo',
        'source-layer': 'transportation',
        minzoom: 9,
        filter: strasse(['secondary']),
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-color': HAUPTSTRASSE, 'line-width': breite([9, 0.6], [12, 1.5], [16, 5]) },
      },
      {
        id: 'strasse-gross',
        type: 'line',
        source: 'swisstopo',
        'source-layer': 'transportation',
        minzoom: 6,
        filter: strasse(['motorway', 'trunk', 'primary']),
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-color': HAUPTSTRASSE, 'line-width': breite([6, 0.8], [10, 1.8], [16, 7]) },
      },
      {
        id: 'bahn',
        type: 'line',
        source: 'swisstopo',
        'source-layer': 'transportation',
        minzoom: 8,
        filter: ['all', ['==', ['geometry-type'], 'LineString'], ['in', ['get', 'class'], ['literal', ['rail']]], ['!=', ['get', 'brunnel'], 'tunnel']],
        paint: { 'line-color': BAHN, 'line-width': breite([8, 0.8], [12, 1.4], [16, 2.4]), 'line-dasharray': [4, 3] },
      },
      {
        id: 'seename',
        type: 'symbol',
        source: 'swisstopo',
        'source-layer': 'water_name',
        minzoom: 8,
        filter: ['==', ['get', 'class'], 'lake'],
        layout: {
          'text-field': ['get', 'name:latin'],
          'text-font': SCHRIFT_SEE,
          'text-size': breite([8, 11], [11, 15], [14, 19]),
          'text-max-width': 8,
          'text-letter-spacing': 0.08,
        },
        paint: { 'text-color': SEENAME, 'text-halo-color': FARBEN.flaeche, 'text-halo-width': 1.2 },
      },
      {
        id: 'ort-klein',
        type: 'symbol',
        source: 'swisstopo',
        'source-layer': 'place',
        minzoom: 10.5, // bei grossem Umkreis nur die wichtigen Orte
        filter: ['in', ['get', 'class'], ['literal', ['village', 'suburb', 'hamlet', 'neighbourhood']]],
        layout: {
          'text-field': ['get', 'name:latin'],
          'text-font': SCHRIFT_ORT,
          'text-size': breite([10.5, 11], [14, 14], [16, 17]),
          'text-max-width': 8,
          'symbol-sort-key': ['to-number', ['get', 'rank'], 99],
        },
        paint: { 'text-color': FARBEN.ortsnamen, 'text-halo-color': FARBEN.flaeche, 'text-halo-width': 1.5, 'text-opacity': 0.85 },
      },
      {
        id: 'ort-gross',
        type: 'symbol',
        source: 'swisstopo',
        'source-layer': 'place',
        minzoom: 5,
        filter: ['in', ['get', 'class'], ['literal', ['city', 'town']]],
        layout: {
          'text-field': ['get', 'name:latin'],
          'text-font': SCHRIFT_STADT,
          'text-size': breite([5, 12], [9, 15], [12, 19], [16, 26]),
          'text-max-width': 8,
          'symbol-sort-key': ['to-number', ['get', 'rank'], 99],
        },
        paint: { 'text-color': FARBEN.ortsnamen, 'text-halo-color': FARBEN.flaeche, 'text-halo-width': 1.6 },
      },
    ],
  };
}
