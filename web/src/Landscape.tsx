import type { Period } from './dayPeriod'

const palettes = {
  morning: {
    sky:'#82b9cc', horizon:'#ffda96', light:'#fff4bb', sunY:70,
    far:'#e09a80', rock:'#ac7980', snow:'#fff0cd', shade:'#816983',
    ridge:'#626884', middle:'#415f76', near:'#254c61', forest:'#143a50',
  },
  day: {
    sky:'#47b2da', horizon:'#def8fa', light:'#fffef2', sunY:37,
    far:'#80c7d7', rock:'#48a0ba', snow:'#f3ffff', shade:'#3185a5',
    ridge:'#288ba0', middle:'#127983', near:'#006670', forest:'#005761',
  },
  evening: {
    sky:'#95567e', horizon:'#ff985e', light:'#ffdc80', sunY:58,
    far:'#cb6560', rock:'#9a536c', snow:'#ffc490', shade:'#734365',
    ridge:'#653e65', middle:'#4d3458', near:'#342846', forest:'#221e37',
  },
  night: {
    sky:'#0e153b', horizon:'#526ba6', light:'#e1f4ff', sunY:40,
    far:'#425583', rock:'#344678', snow:'#a4c4ed', shade:'#263765',
    ridge:'#233663', middle:'#17294e', near:'#101e3d', forest:'#09152e',
  },
}

function Stars() {
  return <g fill="#e1f4ff">
    {Array.from({ length: 68 }, (_,i) =>
      <circle key={i} cx={247 + (i*137)%587} cy={4 + (i*i*11+i*7)%79}
        r={i%4 === 0 ? 1 : .55} opacity={.45 + (i%6)/11} />)}
    {[395,581,746].map((x,i) => <path key={x} transform={`translate(${x} ${[20,34,15][i]})`}
      d="M0 -4L.8 -.8 4 0 .8 .8 0 4 -.8 .8 -4 0 -.8 -.8Z" />)}
  </g>
}

export function Landscape({ period }: { period: Period }) {
  const c = palettes[period]
  const night = period === 'night'
  return <svg className="landscape" aria-hidden="true" viewBox="0 0 840 180" preserveAspectRatio="none" fill="none">
    <defs>
      <linearGradient id="wp-sky" x2="0" y2=".55">
        <stop stopColor={c.sky}/>
        <stop offset="1" stopColor={c.horizon}/>
      </linearGradient>
      <radialGradient id="wp-halo">
        <stop stopColor={c.light} stopOpacity={night ? .32 : .9}/>
        <stop offset="1" stopColor={c.light} stopOpacity="0"/>
      </radialGradient>
    <path id="wp-pine" d="M0 0l-3 10 1.6-.7L-5 17l2-.7-4 9h14l-4-9 2 .7-3.6-7.7L3 10z"/>
    <g id="wp-grove">
      <use href="#wp-pine" x="0" y="12"/>
      <use href="#wp-pine" x="8" y="6"/>
      <use href="#wp-pine" x="17" y="10"/>
      <use href="#wp-pine" x="24"/>
      <use href="#wp-pine" x="32" y="14"/>
      <use href="#wp-pine" x="38" y="8"/>
      <use href="#wp-pine" x="48" y="5"/>
      <path d="M0 32l24-12 24 6v14H0z"/>
    </g>
  </defs>
    <path fill="url(#wp-sky)" d="M0 0h840v180H0z"/>
    {night && <Stars />}
    <g transform={`translate(674 ${c.sunY})`}>
      <circle fill="url(#wp-halo)" r={night ? 64 : 150}/>
      {night ? <path fill={c.light} d="M10 -18A21 21 0 1 0 20 9A19 19 0 0 1 10 -18Z"/> :
        <circle fill={c.light} r={period === 'day' ? 21 : 29}/>}
    </g>
    {!night && <path fill="#fff" opacity=".35" d="M534 55h160l-53-3-25-3-17 1-30 3zM683 35h131l-39-3-27-4-10 2-28 1zM380 41h93l-34-4-14 1z"/>}
  <path fill={c.far} d="M0 118l321-46 54 21 28-14 19 5 41-15 80 13 27-9 23 3 19-9 21 9 23 2 47-20 23 5 53-26 61 24v119H0z"/>
  <path fill={c.rock} d="M142 143l142-42 45-6 71-45 18 2 21 16 24-9 13-9 12-3 28-25 16 16 13 5 22 17 12-2 23 17 16 3 31 16 26 3 30 18 135 28v37H142z"/>
  <path fill={c.snow} d="M516 22l16 16 13 5 22 17 12-2 23 17-28-10-9 5-28-16-9-10-5 1-6-10-4 10-13 12 3-10-19 18-14 2-26 16 14-13 18-20 12-3zM400 50l18 2 21 16-23-9 5 10-18-12-5 9-17 7 11-11-18 5z"/>
  <path fill={c.shade} d="M516 35l-1 27-13 14-10 23 32-27-2 8 19 9 14 29 69 14-55-41-33-15 3-10-11-22-5 1zM271 145l128-78-7 17 49-7-27 21 16-2 45-20-4 13 31-20-66 64z"/>
  <path fill={c.ridge} d="M195 180L355 159l93-43 34-3 33-15 24 5 25-16 29 3 47 20 40-20 25-16 17 1 43-25 26 14 49-25v141H355z"/>
  <path fill={c.middle} d="M154 180L276 140l43-22 49-4 59 12 29 14 56 5 93-34 25-1 22-10 32-4 19-9 17-1 74-23 13 5 33-8v120H276z"/>
  <path fill={c.near} d="M105 180L185 153l144-28 63 9 65 19 99-17 60-4 67-14 48-16 29-3 80-26v107H185z"/>
  <g fill={c.forest}>
    <path d="M191 180l141-36 107 4 80 10 62 12 97-15 101-26 61-16v67z"/>
    <use href="#wp-grove" transform="translate(701 137) scale(.5)"/>
    <use href="#wp-grove" transform="translate(731 128) scale(.61)"/>
    <use href="#wp-grove" transform="translate(762 115) scale(.75)"/>
    <use href="#wp-grove" transform="translate(801 96)"/>
  </g>
  </svg>
}
