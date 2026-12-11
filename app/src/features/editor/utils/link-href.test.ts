import { describe, expect, it } from 'vitest'
import {
  extractHrefVariableIds,
  hasHrefVariables,
  isNavigableHref,
  isNavigableHrefTemplate,
  resolveHrefVariables,
  splitHrefSegments,
} from './link-href'

const RBD_URL = 'https://admision.mineduc.cl/vitrina-vue/establecimiento/{{rbd}}'

describe('link-href', () => {
  it('extracts variable ids in order, without duplicates, including dynamic ids', () => {
    expect(extractHrefVariableIds(RBD_URL)).toEqual(['rbd'])
    expect(
      extractHrefVariableIds('https://x.cl/{{ a }}/{{group:code}}/{{a}}?v={{b.c-d_e}}')
    ).toEqual(['a', 'group:code', 'b.c-d_e'])
    expect(extractHrefVariableIds('https://x.cl/{{not valid}}')).toEqual([])
    expect(extractHrefVariableIds(null)).toEqual([])
  })

  it('detects tokens', () => {
    expect(hasHrefVariables(RBD_URL)).toBe(true)
    expect(hasHrefVariables('https://x.cl/{rbd}')).toBe(false)
    expect(hasHrefVariables(undefined)).toBe(false)
  })

  it('splits an href into text and variable segments', () => {
    expect(splitHrefSegments('https://x.cl/{{rbd}}/info')).toEqual([
      { type: 'text', value: 'https://x.cl/' },
      { type: 'variable', variableId: 'rbd' },
      { type: 'text', value: '/info' },
    ])
    expect(splitHrefSegments('{{url}}')).toEqual([{ type: 'variable', variableId: 'url' }])
  })

  it('percent-encodes values inside an address', () => {
    const values: Record<string, string> = { rbd: '12345', name: 'San José/Norte' }
    expect(resolveHrefVariables(RBD_URL, (id) => values[id])).toBe(
      'https://admision.mineduc.cl/vitrina-vue/establecimiento/12345'
    )
    expect(resolveHrefVariables('https://x.cl/?q={{name}}', (id) => values[id])).toBe(
      'https://x.cl/?q=San%20Jos%C3%A9%2FNorte'
    )
  })

  it('inserts a whole-href token raw so a variable can hold a full URL', () => {
    expect(resolveHrefVariables(' {{ portal }} ', () => 'https://x.cl/a b?c=1')).toBe(
      'https://x.cl/a b?c=1'
    )
  })

  it('substitutes missing values with an empty string', () => {
    expect(resolveHrefVariables(RBD_URL, () => undefined)).toBe(
      'https://admision.mineduc.cl/vitrina-vue/establecimiento/'
    )
    expect(resolveHrefVariables('{{portal}}', () => null)).toBe('')
  })

  it('only follows http(s), mailto and tel addresses without tokens', () => {
    expect(isNavigableHref('https://x.cl')).toBe(true)
    expect(isNavigableHref('HTTP://x.cl')).toBe(true)
    expect(isNavigableHref('mailto:a@x.cl')).toBe(true)
    expect(isNavigableHref('tel:+56900000000')).toBe(true)
    expect(isNavigableHref(RBD_URL)).toBe(false)
    expect(isNavigableHref('javascript:alert(1)')).toBe(false)
    expect(isNavigableHref('www.x.cl')).toBe(false)
    expect(isNavigableHref('')).toBe(false)
    expect(isNavigableHref(null)).toBe(false)
  })

  it('judges address templates by what they can resolve to', () => {
    expect(isNavigableHrefTemplate(RBD_URL)).toBe(true)
    expect(isNavigableHrefTemplate('{{portal}}')).toBe(true)
    expect(isNavigableHrefTemplate('{{host}}/path')).toBe(false)
    expect(isNavigableHrefTemplate('javascript:{{x}}')).toBe(false)
    expect(isNavigableHrefTemplate('')).toBe(false)
  })
})
