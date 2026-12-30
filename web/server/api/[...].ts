import { defineEventHandler, getRequestURL, proxyRequest } from 'h3'

export default defineEventHandler((event) => {
 const { pathname, search } = getRequestURL(event)
 return proxyRequest(event, 'http://api:8081' + pathname + search)
})
