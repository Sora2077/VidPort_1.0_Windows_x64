import {test} from 'node:test';
import assert from 'node:assert/strict';
import {videoFrom,normalize,busy} from './extension/video.mjs';
const id = 'AV12z_x6F-8';
test('watch, mobile, shared links, Shorts, embedded and recorded live videos',()=>{
 for(const url of [
   'https://www.youtube.com/watch?v='+id+'&list=x&index=40&t=23',
   'https://m.youtube.com/watch?t=3&v='+id,
   'https://youtu.be/'+id+'?si=abc',
   'https://www.youtu.be/'+id,
   'https://youtube.com/shorts/'+id+'/',
   'https://www.youtube.com/embed/'+id+'?autoplay=1',
   'https://www.youtube.com/live/'+id,
 ]){
   const info = videoFrom({url,title:'(5) Красивое видео - YouTube'});
   assert.equal(info.id,id);assert.equal(info.title,'Красивое видео');
   assert.equal(info.shorts,url.includes('/shorts/'));
 }
});
test('no external hosts, arbitrary URLs or playlists',()=>{
 for(const url of ['','not a url','file:///c:/test','chrome://extensions/','https://youtube.com','https://www.youtube.com/playlist?list='+id,
   'https://youtube.com/watch?v=abc','https://youtu.be/'+id+'/foo','https://youtu.be/'+id+'1',
   'https://example.com/watch?v='+id,'https://youtube.com.evil.test/watch?v='+id,
   'https://evil.test@youtube.com/watch?v='+id,'https://youtube.com:8080/watch?v='+id,
   'https://www.youtube.com/watch?v=..%2F..%2Fx','https://youtu.be/'+id+'%26bad']){
  assert.equal(videoFrom({url}),null,url);
 }
 assert.equal(videoFrom(null),null);
});
test('settings and progress state',()=>{
 assert.equal(normalize('480'),'480');assert.equal(normalize('bogus'),'1080');
 assert.equal(busy({type:'progress'}),true);assert.equal(busy({type:'cancelling'}),true);
 assert.equal(busy({type:'done'}),false);assert.equal(busy(undefined),false);
});
