// Stroke icons of the approved design (16 x 16 grid), as data so no markup string is ever parsed.
/** @typedef {'overview'|'activity'|'asks'|'learn'|'rules'|'sessions'|'search'|'health'|'settings'|'inbox'|'command'|'query'|'close'|'lock'|'info'|'more'|'sun'|'moon'|'help'|'docs'|'chevl'|'chevr'|'check'} IconName */

/** @type {Readonly<Record<IconName, ReadonlyArray<readonly [string, Record<string, string>]>>>} */
export const ICON_PATHS = Object.freeze({
  "overview": [
    [
      "rect",
      {
        "x": "2",
        "y": "2",
        "width": "5",
        "height": "5",
        "rx": "1"
      }
    ],
    [
      "rect",
      {
        "x": "9",
        "y": "2",
        "width": "5",
        "height": "5",
        "rx": "1"
      }
    ],
    [
      "rect",
      {
        "x": "2",
        "y": "9",
        "width": "5",
        "height": "5",
        "rx": "1"
      }
    ],
    [
      "rect",
      {
        "x": "9",
        "y": "9",
        "width": "5",
        "height": "5",
        "rx": "1"
      }
    ]
  ],
  "activity": [
    [
      "path",
      {
        "d": "M2 4h12M2 8h12M2 12h8"
      }
    ]
  ],
  "asks": [
    [
      "path",
      {
        "d": "M8 1.8 13.5 4v4c0 3-2.3 5.2-5.5 6.2C4.8 13.2 2.5 11 2.5 8V4z"
      }
    ],
    [
      "path",
      {
        "d": "m5.8 8 1.7 1.7 3-3.2"
      }
    ]
  ],
  "learn": [
    [
      "path",
      {
        "d": "M8 2v2M3.5 4 5 5.5M12.5 4 11 5.5"
      }
    ],
    [
      "path",
      {
        "d": "M5.5 10a3.5 3.5 0 1 1 5 0c-.6.5-.8 1-.8 1.8H6.3c0-.8-.2-1.3-.8-1.8zM6.5 14h3"
      }
    ]
  ],
  "rules": [
    [
      "path",
      {
        "d": "M5.5 2.5C4 2.5 4 3.5 4 5s0 2.5-1.5 3C4 8.5 4 9.5 4 11s0 2.5 1.5 2.5M10.5 2.5C12 2.5 12 3.5 12 5s0 2.5 1.5 3c-1.500.5-1.500 1.500-1.500 3s0 2.500-1.500 2.500"
      }
    ]
  ],
  "sessions": [
    [
      "path",
      {
        "d": "M2 4h7M5 8h9M3 12h6"
      }
    ],
    [
      "circle",
      {
        "cx": "12",
        "cy": "4",
        "r": "1.2"
      }
    ],
    [
      "circle",
      {
        "cx": "3",
        "cy": "8",
        "r": "1.2"
      }
    ],
    [
      "circle",
      {
        "cx": "12",
        "cy": "12",
        "r": "1.2"
      }
    ]
  ],
  "search": [
    [
      "circle",
      {
        "cx": "7",
        "cy": "7",
        "r": "4.5"
      }
    ],
    [
      "path",
      {
        "d": "m10.5 10.5 3.5 3.5"
      }
    ]
  ],
  "health": [
    [
      "path",
      {
        "d": "M1.5 8h3l2-4.5 3 9 2-4.5h3"
      }
    ]
  ],
  "settings": [
    [
      "path",
      {
        "d": "M2 4.5h6M11 4.5h3M2 11.5h2M7 11.5h7"
      }
    ],
    [
      "circle",
      {
        "cx": "9.5",
        "cy": "4.5",
        "r": "1.5"
      }
    ],
    [
      "circle",
      {
        "cx": "5.5",
        "cy": "11.5",
        "r": "1.5"
      }
    ]
  ],
  "inbox": [
    [
      "path",
      {
        "d": "M2 9.5 4 3h8l2 6.5V13H2z"
      }
    ],
    [
      "path",
      {
        "d": "M2 9.5h3.5l.7 1.5h3.6l.7-1.5H14"
      }
    ]
  ],
  "command": [
    [
      "path",
      {
        "d": "M5.5 5.5h5v5h-5zM5.5 5.5v-2a1.800 1.800 0 1 0-1.800 1.800zM10.5 5.5v-2a1.800 1.800 0 1 1 1.800 1.800zM5.5 10.5v2a1.800 1.800 0 1 1-1.800-1.800zM10.5 10.5v2a1.800 1.800 0 1 0 1.800-1.800z"
      }
    ]
  ],
  "query": [
    [
      "path",
      {
        "d": "M2.500 4h11M2.500 8h6M2.500 12h8"
      }
    ],
    [
      "path",
      {
        "d": "m11 10 2 2 2-2.500",
        "transform": "translate(-1 0)"
      }
    ]
  ],
  "close": [
    [
      "path",
      {
        "d": "m4 4 8 8M12 4l-8 8"
      }
    ]
  ],
  "lock": [
    [
      "rect",
      {
        "x": "3.500",
        "y": "7",
        "width": "9",
        "height": "6.500",
        "rx": "1.500"
      }
    ],
    [
      "path",
      {
        "d": "M5.500 7V5.500a2.500 2.500 0 0 1 5 0V7"
      }
    ]
  ],
  "more": [
    ["circle", { "cx": "3.5", "cy": "8", "r": "0.6" }],
    ["circle", { "cx": "8", "cy": "8", "r": "0.6" }],
    ["circle", { "cx": "12.5", "cy": "8", "r": "0.6" }]
  ],
  "sun": [
    ["circle", { "cx": "8", "cy": "8", "r": "2.8" }],
    ["path", { "d": "M8 1.5v1.5M8 13v1.5M1.5 8H3M13 8h1.5M3.4 3.4l1 1M11.6 11.6l1 1M3.4 12.6l1-1M11.6 4.4l1-1" }]
  ],
  "moon": [
    ["path", { "d": "M13.5 9.5A5.5 5.5 0 1 1 6.5 2.5a4.5 4.5 0 0 0 7 7z" }]
  ],
  "help": [
    ["circle", { "cx": "8", "cy": "8", "r": "6" }],
    ["path", { "d": "M6.2 6.2a1.9 1.9 0 1 1 2.6 1.8c-.5.3-.8.7-.8 1.3M8 11.5v.2" }]
  ],
  "docs": [
    ["path", { "d": "M3.5 2.5h6l3 3v8h-9z" }],
    ["path", { "d": "M9.5 2.5v3h3M5.5 8.5h5M5.5 11h3" }]
  ],
  "chevl": [
    ["path", { "d": "M10 3.5 5.5 8l4.500 4.500" }]
  ],
  "chevr": [
    ["path", { "d": "M6 3.5 10.500 8 6 12.500" }]
  ],
  "check": [
    ["path", { "d": "m3.500 8.500 3 3 6-7" }]
  ],
  "info": [
    [
      "circle",
      {
        "cx": "8",
        "cy": "8",
        "r": "5.800"
      }
    ],
    [
      "path",
      {
        "d": "M8 7.200v3.500M8 5.200v.1"
      }
    ]
  ]
});
