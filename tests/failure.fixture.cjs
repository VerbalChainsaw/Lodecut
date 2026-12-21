const test = require('node:test');
test('rtk-failure-probe',()=>{
 for(let i=0;i<250;i++) console.log('repeat identical build message');
 throw new Error('UNIQUE_ERROR_462');
});
